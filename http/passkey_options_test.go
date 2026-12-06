package fbhttp

import (
	"os"
	"path/filepath"

	"encoding/json"
	"github.com/asdine/storm/v3"
	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/users"
)

type memoryMFAStore map[uint][]byte

func (m memoryMFAStore) Get(id uint) ([]byte, error) {
	if v, ok := m[id]; ok {
		return v, nil
	}
	return nil, fberrors.ErrNotExist
}
func (m memoryMFAStore) Save(id uint, c []byte) error { m[id] = c; return nil }
func (m memoryMFAStore) Delete(id uint) error         { delete(m, id); return nil }

// The registration options must expose publicKey exactly once: the browser
// reads publicKey.challenge and publicKey.user.id directly.
func TestPasskeyBeginReturnsFlatPublicKey(t *testing.T) {
	d := &data{
		settings: &settings.Settings{Key: make([]byte, 64), AuthMethod: "noauth"},
		server:   &settings.Server{WebAuthnRPID: "example.com", WebAuthnOrigins: []string{"https://example.com"}},
		store:    &storage.Storage{MFA: memoryMFAStore{}},
		user:     &users.User{ID: 1, Username: "user"},
	}
	rec := httptest.NewRecorder()
	status, err := passkeyBeginHandler(rec, httptest.NewRequest(http.MethodPost, "/api/mfa/passkey", nil), d)
	if err != nil || (status != 0 && status != http.StatusOK) {
		t.Fatalf("unexpected result: status=%d err=%v", status, err)
	}

	var body struct {
		Transaction string `json:"transaction"`
		PublicKey   struct {
			Challenge string `json:"challenge"`
			User      struct {
				ID string `json:"id"`
			} `json:"user"`
			Nested json.RawMessage `json:"publicKey"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.PublicKey.Nested != nil {
		t.Fatal("publicKey is nested twice")
	}
	if body.PublicKey.Challenge == "" || body.PublicKey.User.ID == "" || body.Transaction == "" {
		t.Fatalf("missing challenge, user id or transaction: %s", rec.Body.String())
	}
}

// Previews embed same-origin files in a frame or object, so the policy must
// be SAMEORIGIN: DENY breaks the PDF preview, anything weaker allows
// cross-origin framing.
func TestFramingPolicyIsSameOrigin(t *testing.T) {
	db, err := storm.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	st, err := bolt.NewStorage(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Settings.Save(&settings.Settings{Key: []byte("key")}); err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(nil, nil, nil, st, &settings.Server{Root: t.TempDir()}, os.DirFS(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q, want SAMEORIGIN", got)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("unexpected CSP %q", csp)
	}
}
