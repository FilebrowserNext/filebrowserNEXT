package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
)

const (
	// APITokenPrefix marks long-lived API tokens so middleware can distinguish
	// them from session JWTs without touching the database.
	APITokenPrefix = "fbn_"

	apiTokenEntropyBytes = 32

	// APITokenScopeRead allows read-only API and WebDAV operations.
	APITokenScopeRead = "read"
	// APITokenScopeWrite allows read and write API and WebDAV operations.
	APITokenScopeWrite = "write"
	// APITokenScopeAdmin allows administrator API operations when owned by an admin.
	APITokenScopeAdmin = "admin"
)

// GenerateAPIToken creates a high-entropy plaintext token, its SHA-256 hex
// digest for storage, and a short display prefix.
func GenerateAPIToken() (raw, hash, prefix string, err error) {
	buf := make([]byte, apiTokenEntropyBytes)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	raw = APITokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	hash = HashAPIToken(raw)
	prefix = raw[:12] + "..."
	return raw, hash, prefix, nil
}

// HashAPIToken returns the hex-encoded SHA-256 digest of raw.
func HashAPIToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NormalizeAPITokenScopes validates, deduplicates and sorts requested scopes.
func NormalizeAPITokenScopes(requested []string, isAdmin bool) ([]string, bool) {
	if len(requested) == 0 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(requested))
	out := make([]string, 0, len(requested))
	for _, s := range requested {
		s = strings.ToLower(strings.TrimSpace(s))
		switch s {
		case APITokenScopeRead, APITokenScopeWrite:
		case APITokenScopeAdmin:
			if !isAdmin {
				return nil, false
			}
		default:
			return nil, false
		}
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out, true
}
