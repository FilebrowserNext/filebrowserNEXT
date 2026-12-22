package fbhttp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/storage"
)

const (
	apiTokenPrefix      = storage.APITokenPrefix
	maxAPITokenNameLen  = 100
	maxAPITokensPerUser = 50
	lastUsedWriteWindow = time.Minute

	tokenScopeRead  = storage.APITokenScopeRead
	tokenScopeWrite = storage.APITokenScopeWrite
	tokenScopeAdmin = storage.APITokenScopeAdmin
)

var tokensMu sync.Mutex

// withSessionUser allows only interactive JWT sessions, rejecting long-lived
// API tokens to prevent privilege escalation on security-sensitive endpoints.
func withSessionUser(fn handleFunc) handleFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if d.tokenScopes != nil {
			return http.StatusForbidden, nil
		}
		return fn(w, r, d)
	})
}

func generateAPIToken() (raw, hash, prefix string, err error) {
	return storage.GenerateAPIToken()
}

func hashAPIToken(raw string) string {
	return storage.HashAPIToken(raw)
}

func extractBearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if len(authHeader) <= 7 || !strings.EqualFold(authHeader[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(authHeader[7:])
}

func isAPIToken(token string) bool {
	return strings.HasPrefix(token, apiTokenPrefix) && len(token) >= len(apiTokenPrefix)+16
}

func hasScope(scopes []string, wanted ...string) bool {
	for _, w := range wanted {
		if slices.Contains(scopes, w) {
			return true
		}
	}
	return false
}

func scopeAllowsMethod(scopes []string, method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
		return hasScope(scopes, tokenScopeRead, tokenScopeWrite, tokenScopeAdmin)
	default:
		return hasScope(scopes, tokenScopeWrite, tokenScopeAdmin)
	}
}

func resolveAPIToken(d *data, raw string) (*storage.APIToken, error) {
	if d.store.APITokens == nil || !isAPIToken(raw) {
		return nil, fberrors.ErrNotExist
	}
	hash := hashAPIToken(raw)
	token, err := d.store.APITokens.GetByHash(hash)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(token.TokenHash), []byte(hash)) != 1 {
		return nil, fberrors.ErrNotExist
	}
	if token.ExpiresAt != nil && time.Now().After(*token.ExpiresAt) {
		return nil, fberrors.ErrNotExist
	}
	return token, nil
}

func touchAPIToken(d *data, token *storage.APIToken) {
	if d.store.APITokens == nil || token == nil {
		return
	}
	now := time.Now()
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) >= lastUsedWriteWindow {
		_ = d.store.APITokens.UpdateLastUsed(token.ID, now)
	}
}

func normalizeTokenScopes(requested []string, isAdmin bool) ([]string, bool) {
	return storage.NormalizeAPITokenScopes(requested, isAdmin)
}

var tokensListHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	if d.tokenScopes != nil {
		return http.StatusForbidden, nil
	}
	if d.store.APITokens == nil {
		return http.StatusNotImplemented, nil
	}
	tokens, err := d.store.APITokens.ListByUser(d.user.ID)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	return renderJSON(w, r, tokens)
})

type createAPITokenRequest struct {
	Name          string     `json:"name"`
	Scopes        []string   `json:"scopes"`
	ExpiresInDays int        `json:"expiresInDays,omitempty"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
}

var tokensCreateHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	if d.tokenScopes != nil {
		// Prevent a leaked API token from minting new persistent tokens.
		return http.StatusForbidden, nil
	}
	if d.store.APITokens == nil {
		return http.StatusNotImplemented, nil
	}
	if r.Body == nil {
		return http.StatusBadRequest, fberrors.ErrEmptyRequest
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)

	var req createAPITokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return http.StatusBadRequest, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > maxAPITokenNameLen {
		return http.StatusBadRequest, errors.New("invalid token name")
	}

	scopes, ok := normalizeTokenScopes(req.Scopes, d.user.Perm.Admin)
	if !ok {
		return http.StatusBadRequest, errors.New("invalid token scopes")
	}

	var expiresAt *time.Time
	now := time.Now()
	if req.ExpiresAt != nil {
		if !req.ExpiresAt.After(now) {
			return http.StatusBadRequest, errors.New("expiration must be in the future")
		}
		if req.ExpiresAt.After(now.Add(3650 * 24 * time.Hour)) {
			return http.StatusBadRequest, errors.New("expiration too far in the future")
		}
		exp := req.ExpiresAt.UTC()
		expiresAt = &exp
	} else if req.ExpiresInDays > 0 {
		if req.ExpiresInDays > 3650 {
			return http.StatusBadRequest, errors.New("expiration too far in the future")
		}
		exp := now.Add(time.Duration(req.ExpiresInDays) * 24 * time.Hour).UTC()
		expiresAt = &exp
	} else if req.ExpiresInDays < 0 {
		return http.StatusBadRequest, errors.New("invalid expiration")
	}

	tokensMu.Lock()
	defer tokensMu.Unlock()

	existing, err := d.store.APITokens.ListByUser(d.user.ID)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if len(existing) >= maxAPITokensPerUser {
		return http.StatusConflict, errors.New("too many API tokens")
	}

	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return http.StatusInternalServerError, err
	}
	raw, hash, prefix, err := generateAPIToken()
	if err != nil {
		return http.StatusInternalServerError, err
	}

	record := &storage.APIToken{
		ID:        hex.EncodeToString(idBytes),
		UserID:    d.user.ID,
		Name:      name,
		TokenHash: hash,
		Prefix:    prefix,
		Scopes:    scopes,
		CreatedAt: now.UTC(),
		ExpiresAt: expiresAt,
	}
	if err := d.store.APITokens.Create(record); err != nil {
		return http.StatusInternalServerError, err
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	err = json.NewEncoder(w).Encode(struct {
		Token    string            `json:"token"`
		APIToken *storage.APIToken `json:"apiToken"`
	}{
		Token:    raw,
		APIToken: record,
	})
	return 0, err
})

var tokensDeleteHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	if d.tokenScopes != nil {
		return http.StatusForbidden, nil
	}
	if d.store.APITokens == nil {
		return http.StatusNotImplemented, nil
	}
	id := mux.Vars(r)["id"]
	if id == "" {
		return http.StatusBadRequest, nil
	}
	token, err := d.store.APITokens.GetByID(id)
	if err != nil {
		if errors.Is(err, fberrors.ErrNotExist) {
			return http.StatusNotFound, nil
		}
		return http.StatusInternalServerError, err
	}
	if token.UserID != d.user.ID && !d.user.Perm.Admin {
		return http.StatusForbidden, nil
	}
	if err := d.store.APITokens.Delete(id); err != nil {
		return http.StatusInternalServerError, err
	}
	w.WriteHeader(http.StatusNoContent)
	return 0, nil
})
