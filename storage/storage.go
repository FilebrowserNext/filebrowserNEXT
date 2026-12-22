package storage

import (
	"time"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/share"
	"github.com/filebrowser/filebrowser/v2/users"
)

// RevocationStore manages revoked JWT tokens (JTIs).
type RevocationStore interface {
	Revoke(jti string, expiresAt time.Time) error
	IsRevoked(jti string) bool
}

// MFAStore keeps encrypted multi-factor authentication records. Implementations
// must not expose their contents through the regular user API.
type MFAStore interface {
	Get(userID uint) ([]byte, error)
	Save(userID uint, ciphertext []byte) error
	Delete(userID uint) error
}

// Favorite is a file or folder a user pinned, relative to their scope.
type Favorite struct {
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
}

// FavoriteStore keeps each user's favorites.
type FavoriteStore interface {
	Get(userID uint) ([]Favorite, error)
	Save(userID uint, favorites []Favorite) error
	Delete(userID uint) error
}

// APIToken represents a long-lived Bearer/Basic API token. Only the SHA-256
// hash of the secret is persisted; the plaintext token is returned once on
// creation.
type APIToken struct {
	ID         string     `storm:"id" json:"id"`
	UserID     uint       `storm:"index" json:"userId"`
	Name       string     `json:"name"`
	TokenHash  string     `storm:"unique" json:"-"`
	Prefix     string     `json:"prefix"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// APITokenStore manages long-lived API tokens.
type APITokenStore interface {
	Create(token *APIToken) error
	GetByHash(hash string) (*APIToken, error)
	GetByID(id string) (*APIToken, error)
	ListByUser(userID uint) ([]*APIToken, error)
	UpdateLastUsed(id string, at time.Time) error
	Delete(id string) error
	DeleteByUser(userID uint) error
}

// Storage is a storage powered by a Backend which makes the necessary
// verifications when fetching and saving data to ensure consistency.
type Storage struct {
	Users      users.Store
	Share      *share.Storage
	Auth       *auth.Storage
	Settings   *settings.Storage
	Revocation RevocationStore
	MFA        MFAStore
	Favorites  FavoriteStore
	APITokens  APITokenStore
}
