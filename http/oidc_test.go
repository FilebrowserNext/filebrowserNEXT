package fbhttp

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/asdine/storm/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/diskcache"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"github.com/filebrowser/filebrowser/v2/users"
)

type mockOIDCProvider struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	kid    string

	// lastAuth stores the latest authorization request parameters.
	lastNonce         string
	lastCodeChallenge string
	nextClaims        map[string]any
}

func newMockOIDCProvider(t *testing.T) *mockOIDCProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	m := &mockOIDCProvider{
		key: key,
		kid: "test-key-1",
		nextClaims: map[string]any{
			"sub":                "sub-alice",
			"preferred_username": "alice",
			"email":              "alice@example.org",
			"groups":             []string{"admins", "users"},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                m.server.URL,
			"authorization_endpoint":                m.server.URL + "/authorize",
			"token_endpoint":                        m.server.URL + "/token",
			"jwks_uri":                              m.server.URL + "/jwks",
			"userinfo_endpoint":                     m.server.URL + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})

	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		n := base64.RawURLEncoding.EncodeToString(m.key.PublicKey.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(m.key.PublicKey.E)).Bytes())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kty": "RSA",
					"kid": m.kid,
					"use": "sig",
					"alg": "RS256",
					"n":   n,
					"e":   e,
				},
			},
		})
	})

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		// Verify PKCE S256
		verifier := r.FormValue("code_verifier")
		if m.lastCodeChallenge != "" {
			sum := sha256.Sum256([]byte(verifier))
			gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
			if gotChallenge != m.lastCodeChallenge {
				http.Error(w, "invalid pkce verifier", http.StatusBadRequest)
				return
			}
		}

		now := time.Now()
		claims := jwt.MapClaims{
			"iss":   m.server.URL,
			"aud":   "fb-client",
			"iat":   now.Unix(),
			"exp":   now.Add(5 * time.Minute).Unix(),
			"nonce": m.lastNonce,
		}
		for k, v := range m.nextClaims {
			claims[k] = v
		}

		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = m.kid
		signed, err := tok.SignedString(m.key)
		require.NoError(t, err)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token",
			"token_type":   "Bearer",
			"expires_in":   300,
			"id_token":     signed,
		})
	})

	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func setupOIDCHandler(t *testing.T, oidcCfg *fbAuth.OIDCAuth) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := storm.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	st, err := bolt.NewStorage(db)
	require.NoError(t, err)

	key, err := settings.GenerateKey()
	require.NoError(t, err)

	stg := &settings.Settings{
		Key:                   key,
		AuthMethod:            fbAuth.MethodOIDCAuth,
		MinimumPasswordLength: settings.DefaultMinimumPasswordLength,
		CreateUserDir:         true,
		UserHomeBasePath:      "/users",
		DirMode:               0750,
		FileMode:              0640,
		Defaults: settings.UserDefaults{
			Scope: ".",
			Perm:  users.Permissions{Download: true, Create: true},
		},
	}
	require.NoError(t, st.Settings.Save(stg))
	require.NoError(t, st.Auth.Save(oidcCfg))

	srv := &settings.Server{
		Root: dir,
	}
	require.NoError(t, st.Settings.SaveServer(srv))

	assets := fstest.MapFS{
		"public/index.html": {Data: []byte(`<html>[{[.Json]}]</html>`)},
	}
	h, err := NewHandler(nil, diskcache.NewNoOp(), nil, st, srv, assets)
	require.NoError(t, err)
	return h, dir
}

func TestOIDCEndToEndFlowAndSecurity(t *testing.T) {
	idp := newMockOIDCProvider(t)
	h, root := setupOIDCHandler(t, &fbAuth.OIDCAuth{
		IssuerURL:      idp.server.URL,
		ClientID:       "fb-client",
		ClientSecret:   "super-secret",
		AdminGroup:     "admins",
		AllowedGroups:  []string{"admins", "users"},
		AutoCreateUser: true,
		DisplayName:    "Authentik",
		AllowLocalAuth: false,
	})

	// 1. Local password login is rejected when AllowLocalAuth is false.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"alice","password":"secret"}`))
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusForbidden, loginRec.Code)

	// 2. Initiate OIDC login with an unsafe open-redirect attempt.
	initReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/login?redirect=//evil.example.com/phish", nil)
	initReq.Host = "files.local"
	initRec := httptest.NewRecorder()
	h.ServeHTTP(initRec, initReq)
	require.Equal(t, http.StatusFound, initRec.Code)

	loc, err := url.Parse(initRec.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "/authorize", loc.Path)
	state := loc.Query().Get("state")
	require.NotEmpty(t, state)
	require.Equal(t, "S256", loc.Query().Get("code_challenge_method"))
	idp.lastNonce = loc.Query().Get("nonce")
	idp.lastCodeChallenge = loc.Query().Get("code_challenge")

	cookies := initRec.Result().Cookies()
	require.NotEmpty(t, cookies)
	var stateCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == oidcStateCookieName {
			stateCookie = c
		}
	}
	require.NotNil(t, stateCookie)
	require.True(t, stateCookie.HttpOnly)

	// 3. CSRF test: callback with mismatched state cookie must be rejected.
	badCbReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=abc", nil)
	badCbReq.AddCookie(&http.Cookie{Name: oidcStateCookieName, Value: "wrong-state"})
	badCbRec := httptest.NewRecorder()
	h.ServeHTTP(badCbRec, badCbReq)
	require.Equal(t, http.StatusFound, badCbRec.Code)
	require.Contains(t, badCbRec.Header().Get("Location"), "oidc_error=invalid_state")

	// 4. Valid callback -> issues single-use oidc_code, never puts JWT in URL, sanitizes redirect.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=valid-auth-code", nil)
	cbReq.Host = "files.local"
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	h.ServeHTTP(cbRec, cbReq)
	require.Equal(t, http.StatusFound, cbRec.Code)

	cbLoc, err := url.Parse(cbRec.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "/login", cbLoc.Path)
	require.Empty(t, cbLoc.Query().Get("redirect"), "unsafe open redirect should be sanitized to default /files/")
	oidcCode := cbLoc.Query().Get("oidc_code")
	require.NotEmpty(t, oidcCode)
	require.DirExists(t, filepath.Join(root, "users", "alice"))

	// 5. Exchange single-use code for session JWT.
	exBody, _ := json.Marshal(map[string]string{"code": oidcCode})
	exReq := httptest.NewRequest(http.MethodPost, "/api/auth/oidc/exchange", bytes.NewReader(exBody))
	exRec := httptest.NewRecorder()
	h.ServeHTTP(exRec, exReq)
	require.Equal(t, http.StatusOK, exRec.Code)
	jwtToken := strings.TrimSpace(exRec.Body.String())
	require.Equal(t, 2, strings.Count(jwtToken, "."))

	// 6. Reusing the same oidc_code must fail (single-use).
	exReq2 := httptest.NewRequest(http.MethodPost, "/api/auth/oidc/exchange", bytes.NewReader(exBody))
	exRec2 := httptest.NewRecorder()
	h.ServeHTTP(exRec2, exReq2)
	require.Equal(t, http.StatusForbidden, exRec2.Code)

	// 7. Verify session JWT grants admin access (mapped from "admins" group).
	resReq := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	resReq.Header.Set("X-Auth", jwtToken)
	resRec := httptest.NewRecorder()
	h.ServeHTTP(resRec, resReq)
	require.Equal(t, http.StatusOK, resRec.Code)
}
