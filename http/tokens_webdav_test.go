package fbhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/asdine/storm/v3"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/rules"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"github.com/filebrowser/filebrowser/v2/users"
)

type testEnv struct {
	handler http.Handler
	store   *storage.Storage
	server  *settings.Server
	key     []byte
	root    string
	alice   *users.User
	bob     *users.User
}

func newTokensWebDAVTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	root := filepath.Join(dir, "files")
	if err := os.MkdirAll(filepath.Join(root, "alice"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "bob"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alice", "secret.txt"), []byte("hidden"), 0o600); err != nil {
		t.Fatal(err)
	}

	db, err := storm.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	store, err := bolt.NewStorage(db)
	if err != nil {
		t.Fatal(err)
	}

	key := []byte("0123456789abcdef0123456789abcdef")
	set := &settings.Settings{
		Key:                   key,
		AuthMethod:            fbAuth.MethodJSONAuth,
		MinimumPasswordLength: 6,
		Commands:              map[string][]string{},
		Shell:                 []string{},
	}
	if err := store.Settings.Save(set); err != nil {
		t.Fatal(err)
	}
	if err := store.Auth.Save(&fbAuth.JSONAuth{}); err != nil {
		t.Fatal(err)
	}

	pwd, err := users.ValidateAndHashPwd("Str0ng!Pass#2026", 6)
	if err != nil {
		t.Fatal(err)
	}
	alice := &users.User{
		Username: "alice",
		Password: pwd,
		Scope:    "/alice",
		Perm: users.Permissions{
			Create:   true,
			Rename:   true,
			Modify:   true,
			Delete:   true,
			Download: true,
		},
		Rules: []rules.Rule{{Path: "/secret.txt", Allow: false}},
	}
	bob := &users.User{
		Username: "bob",
		Password: pwd,
		Scope:    "/bob",
		Perm: users.Permissions{
			Create:   true,
			Rename:   true,
			Modify:   true,
			Delete:   true,
			Download: true,
		},
	}
	if err := store.Users.Save(alice); err != nil {
		t.Fatal(err)
	}
	if err := store.Users.Save(bob); err != nil {
		t.Fatal(err)
	}

	srv := &settings.Server{Root: root}
	handler, err := NewHandler(nil, &fakeFileCache{}, &fakeUploadCache{}, store, srv, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}

	return &testEnv{
		handler: handler,
		store:   store,
		server:  srv,
		key:     key,
		root:    root,
		alice:   alice,
		bob:     bob,
	}
}

type fakeFileCache struct{}

func (f *fakeFileCache) Store(_ context.Context, _ string, _ []byte) error { return nil }
func (f *fakeFileCache) Load(_ context.Context, _ string) ([]byte, bool, error) {
	return nil, false, nil
}
func (f *fakeFileCache) Delete(_ context.Context, _ string) error { return nil }

type fakeUploadCache struct{}

func (f *fakeUploadCache) Register(_ string, _ int64, _ func() error) {}
func (f *fakeUploadCache) Complete(_ string)                          {}
func (f *fakeUploadCache) GetLength(_ string) (int64, error)          { return 0, nil }
func (f *fakeUploadCache) Touch(_ string)                             {}
func (f *fakeUploadCache) Close()                                     {}

func (e *testEnv) loginJWT(t *testing.T, username, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed for %s: %d %s", username, rec.Code, rec.Body.String())
	}
	return strings.TrimSpace(rec.Body.String())
}

func TestAPITokenLifecycleAndScopes(t *testing.T) {
	env := newTokensWebDAVTestEnv(t)
	aliceJWT := env.loginJWT(t, "alice", "Str0ng!Pass#2026")
	bobJWT := env.loginJWT(t, "bob", "Str0ng!Pass#2026")

	// Non-admin cannot request admin scope.
	req := httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"bad","scopes":["admin"]}`))
	req.Header.Set("X-Auth", aliceJWT)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-admin admin scope, got %d", rec.Code)
	}

	// Create read-only token.
	req = httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"ro","scopes":["read"],"expiresInDays":7}`))
	req.Header.Set("X-Auth", aliceJWT)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating token, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token    string            `json:"token"`
		APIToken *storage.APIToken `json:"apiToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, apiTokenPrefix) {
		t.Fatalf("unexpected token prefix: %q", created.Token)
	}

	// Hash must not appear in list response.
	req = httptest.NewRequest(http.MethodGet, "/api/tokens", nil)
	req.Header.Set("X-Auth", aliceJWT)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing tokens, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), created.Token) || strings.Contains(rec.Body.String(), "tokenHash") {
		t.Fatalf("token secret or hash leaked in list response: %s", rec.Body.String())
	}

	// Read-only token can GET /api/resources/.
	req = httptest.NewRequest(http.MethodGet, "/api/resources/", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with read token, got %d: %s", rec.Code, rec.Body.String())
	}

	// Read-only token cannot call /api/renew or mutate MFA.
	req = httptest.NewRequest(http.MethodGet, "/api/renew", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 renewing session JWT from API token, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/mfa/totp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 calling /api/mfa/totp from API token, got %d", rec.Code)
	}

	// expiresAt beyond 3650 days is rejected.
	tooFar := time.Now().Add(4000 * 24 * time.Hour).UTC().Format(time.RFC3339)
	req = httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"far","scopes":["read"],"expiresAt":"`+tooFar+`"}`))
	req.Header.Set("X-Auth", aliceJWT)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for expiresAt beyond 3650 days, got %d", rec.Code)
	}

	// Read-only token cannot write or mint new tokens.
	req = httptest.NewRequest(http.MethodPost, "/api/resources/newdir/", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for write with read token, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"nested","scopes":["read"]}`))
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 minting token via API token, got %d", rec.Code)
	}

	// Bob cannot delete Alice's token.
	req = httptest.NewRequest(http.MethodDelete, "/api/tokens/"+created.APIToken.ID, nil)
	req.Header.Set("X-Auth", bobJWT)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting another user's token, got %d", rec.Code)
	}

	// Alice deletes her token -> immediately rejected.
	req = httptest.NewRequest(http.MethodDelete, "/api/tokens/"+created.APIToken.ID, nil)
	req.Header.Set("X-Auth", aliceJWT)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting own token, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/resources/", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revocation, got %d", rec.Code)
	}

	// Expired token is rejected.
	raw, hash, prefix, err := generateAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := env.store.APITokens.Create(&storage.APIToken{
		ID:        "expiredtokenid000000000000000001",
		UserID:    env.alice.ID,
		Name:      "expired",
		TokenHash: hash,
		Prefix:    prefix,
		Scopes:    []string{tokenScopeRead},
		CreatedAt: past.Add(-time.Hour),
		ExpiresAt: &past,
	}); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/resources/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d", rec.Code)
	}
}

func TestWebDAVAuthRulesAndMFA(t *testing.T) {
	env := newTokensWebDAVTestEnv(t)
	aliceJWT := env.loginJWT(t, "alice", "Str0ng!Pass#2026")

	// Unauthenticated request -> 401 with WWW-Authenticate.
	req := httptest.NewRequest("PROPFIND", "/dav/", nil)
	req.Header.Set("Depth", "1")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("expected 401 with WWW-Authenticate, got %d", rec.Code)
	}

	// Create write token for Alice.
	createReq := httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"dav","scopes":["read","write"]}`))
	createReq.Header.Set("X-Auth", aliceJWT)
	createRec := httptest.NewRecorder()
	env.handler.ServeHTTP(createRec, createReq)
	var rw struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &rw)

	// Create read-only token for Alice.
	roReq := httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"dav-ro","scopes":["read"]}`))
	roReq.Header.Set("X-Auth", aliceJWT)
	roRec := httptest.NewRecorder()
	env.handler.ServeHTTP(roRec, roReq)
	var ro struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(roRec.Body.Bytes(), &ro)

	// MKCOL + PUT + GET + DELETE with Basic Auth using API token.
	req = httptest.NewRequest("MKCOL", "/dav/docs", nil)
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("MKCOL failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/dav/docs/hello.txt", strings.NewReader("bonjour"))
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/dav/docs/hello.txt", nil)
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || string(body) != "bonjour" {
		t.Fatalf("GET failed: %d %q", rec.Code, string(body))
	}

	// Read-only token must not overwrite via PUT.
	req = httptest.NewRequest(http.MethodPut, "/dav/docs/hello.txt", strings.NewReader("pwned"))
	req.SetBasicAuth("alice", ro.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for PUT with read-only token, got %d", rec.Code)
	}

	// Rule-denied file (/secret.txt) must not be readable or listed.
	req = httptest.NewRequest(http.MethodGet, "/dav/secret.txt", nil)
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("expected 403/404 for rule-denied file, got %d", rec.Code)
	}

	req = httptest.NewRequest("PROPFIND", "/dav/", nil)
	req.Header.Set("Depth", "1")
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND failed: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret.txt") {
		t.Fatalf("rule-denied file leaked in PROPFIND: %s", rec.Body.String())
	}

	// Recursive rule check: deleting or moving a folder containing a denied
	// descendant must be rejected.
	if err := os.MkdirAll(filepath.Join(env.root, "alice", "folder"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.root, "alice", "folder", "blocked.txt"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	env.alice.Rules = append(env.alice.Rules, rules.Rule{Path: "/folder/blocked.txt", Allow: false})
	if err := env.store.Users.Save(env.alice); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodDelete, "/dav/folder", nil)
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if _, err := os.Stat(filepath.Join(env.root, "alice", "folder", "blocked.txt")); err != nil {
		t.Fatalf("rule-denied descendant was deleted via WebDAV DELETE: %v", err)
	}

	// Lock systems are isolated per user.
	pool := newWebDAVLockPool()
	if pool.forUser(env.alice.ID) == pool.forUser(env.bob.ID) {
		t.Fatal("expected distinct WebDAV LockSystem per user")
	}

	// DELETE works with write token, and MOVE with full /dav/ Destination works.
	req = httptest.NewRequest("MOVE", "/dav/docs/hello.txt", nil)
	req.Header.Set("Destination", "http://example.com/dav/docs/moved.txt")
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusNoContent {
		t.Fatalf("MOVE failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/dav/docs/moved.txt", nil)
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE failed: %d", rec.Code)
	}

	// Subpath proxy deployment (--baseURL=/files): PROPFIND hrefs and MOVE
	// Destination must include the full /files/dav/ prefix.
	subSrv := &settings.Server{Root: env.root, BaseURL: "/files"}
	subHandler, err := NewHandler(nil, &fakeFileCache{}, &fakeUploadCache{}, env.store, subSrv, os.DirFS(env.root))
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPut, "/files/dav/docs/sub.txt", strings.NewReader("sub"))
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	subHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("subpath PUT failed: %d", rec.Code)
	}
	req = httptest.NewRequest("PROPFIND", "/files/dav/docs/", nil)
	req.Header.Set("Depth", "1")
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	subHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMultiStatus || !strings.Contains(rec.Body.String(), "/files/dav/docs/sub.txt") {
		t.Fatalf("subpath PROPFIND href mismatch: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("MOVE", "/files/dav/docs/sub.txt", nil)
	req.Host = "proxy.example.org"
	req.Header.Set("Destination", "https://proxy.example.org/files/dav/docs/sub2.txt")
	req.SetBasicAuth("alice", rw.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	subHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusNoContent {
		t.Fatalf("subpath MOVE failed: %d %s", rec.Code, rec.Body.String())
	}

	// MFA-enabled account must be rejected with password-only Basic Auth,
	// while still accepted with an API token.
	mfaData := &data{store: env.store, settings: &settings.Settings{Key: env.key}}
	if err := saveMFA(mfaData, env.alice.ID, &mfaRecord{TOTPSecret: "JBSWY3DPEHPK3PXP"}); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("PROPFIND", "/dav/", nil)
	req.SetBasicAuth("alice", "Str0ng!Pass#2026")
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for password-only WebDAV when MFA is enabled, got %d", rec.Code)
	}

	req = httptest.NewRequest("PROPFIND", "/dav/", nil)
	req.SetBasicAuth("alice", ro.Token)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("expected 207 for API token WebDAV when MFA is enabled, got %d", rec.Code)
	}
}
