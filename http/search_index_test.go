package fbhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/asdine/storm/v3"
	"github.com/stretchr/testify/require"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/diskcache"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"github.com/filebrowser/filebrowser/v2/users"
)

func TestIndexedSearchAndCachedFolderSizesHTTP(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "projects", "sub"), 0750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "projects", "a.txt"), []byte("12345"), 0640))
	require.NoError(t, os.WriteFile(filepath.Join(root, "projects", "sub", "b.txt"), []byte("1234567890"), 0640))

	db, err := storm.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	st, err := bolt.NewStorage(db)
	require.NoError(t, err)

	key, err := settings.GenerateKey()
	require.NoError(t, err)

	stg := &settings.Settings{
		Key:                   key,
		AuthMethod:            fbAuth.MethodNoAuth,
		MinimumPasswordLength: settings.DefaultMinimumPasswordLength,
	}
	require.NoError(t, st.Settings.Save(stg))
	require.NoError(t, st.Auth.Save(&fbAuth.NoAuth{}))

	srv := &settings.Server{
		Root:              root,
		EnableSearchIndex: true,
		CacheFolderSizes:  true,
	}
	require.NoError(t, st.Settings.SaveServer(srv))

	adminPwd, err := users.HashPwd("supersecret123")
	require.NoError(t, err)
	require.NoError(t, st.Users.Save(&users.User{
		ID:       1,
		Username: "admin",
		Password: adminPwd,
		Scope:    ".",
		Perm:     users.Permissions{Admin: true, Download: true},
	}))

	assets := fstest.MapFS{
		"public/index.html": {Data: []byte(`<html>[{[.Json]}]</html>`)},
	}
	h, err := NewHandler(nil, diskcache.NewNoOp(), nil, st, srv, assets)
	require.NoError(t, err)

	// Login with NoAuth to obtain a session JWT
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/login", nil))
	require.Equal(t, http.StatusOK, loginRec.Code)
	jwtToken := strings.TrimSpace(loginRec.Body.String())

	// Wait until the background index finishes its initial scan and folder size appears on /api/resources/
	require.Eventually(t, func() bool {
		req := httptest.NewRequest(http.MethodGet, "/api/resources/", nil)
		req.Header.Set("X-Auth", jwtToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			return false
		}
		var body struct {
			Size  int64 `json:"size"`
			Items []struct {
				Name  string `json:"name"`
				IsDir bool   `json:"isDir"`
				Size  int64  `json:"size"`
			} `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			return false
		}
		for _, it := range body.Items {
			if it.Name == "projects" && it.IsDir && it.Size == 15 {
				return body.Size == 15
			}
		}
		return false
	}, 3*time.Second, 30*time.Millisecond)

	// Search via /api/search/ and check size field is populated for both folder and file
	sReq := httptest.NewRequest(http.MethodGet, "/api/search/?query=sub", nil)
	sReq.Header.Set("X-Auth", jwtToken)
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	require.Equal(t, http.StatusOK, sRec.Code)

	lines := strings.Split(strings.TrimSpace(sRec.Body.String()), "\n")
	require.Len(t, lines, 1)
	var item map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &item))
	require.Equal(t, "projects/sub", item["path"])
	require.Equal(t, true, item["dir"])
	require.Equal(t, float64(10), item["size"])
}
