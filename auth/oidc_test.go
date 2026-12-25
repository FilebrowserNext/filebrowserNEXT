package auth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/users"
)

type memoryUserStore struct {
	users map[string]*users.User
}

func newMemoryUserStore() *memoryUserStore {
	return &memoryUserStore{users: map[string]*users.User{}}
}

func (m *memoryUserStore) Get(_ string, _ bool, id interface{}) (*users.User, error) {
	name, ok := id.(string)
	if !ok {
		return nil, fberrors.ErrNotExist
	}
	u, ok := m.users[name]
	if !ok {
		return nil, fberrors.ErrNotExist
	}
	cp := *u
	return &cp, nil
}

func (m *memoryUserStore) Gets(_ string, _ bool) ([]*users.User, error) { return nil, nil }
func (m *memoryUserStore) GetByScope(_ string) (*users.User, error)     { return nil, fberrors.ErrNotExist }
func (m *memoryUserStore) Update(u *users.User, _ ...string) error {
	cp := *u
	m.users[u.Username] = &cp
	return nil
}
func (m *memoryUserStore) Save(u *users.User) error {
	cp := *u
	m.users[u.Username] = &cp
	return nil
}
func (m *memoryUserStore) SaveProvisioned(u *users.User, _ bool) error {
	return m.Save(u)
}
func (m *memoryUserStore) Delete(_ interface{}) error { return nil }
func (m *memoryUserStore) LastUpdate(_ uint) int64    { return 0 }

func TestOIDCAuthValidate(t *testing.T) {
	t.Parallel()

	require.Error(t, OIDCAuth{}.Validate())
	require.Error(t, OIDCAuth{IssuerURL: "ftp://example.com", ClientID: "id"}.Validate())
	require.Error(t, OIDCAuth{IssuerURL: "https://idp.example.com"}.Validate())
	require.Error(t, OIDCAuth{IssuerURL: "https://idp.example.com", ClientID: "id", RedirectURL: "not-a-url"}.Validate())
	require.NoError(t, OIDCAuth{IssuerURL: "https://idp.example.com", ClientID: "id"}.Validate())
	require.NoError(t, OIDCAuth{IssuerURL: "https://idp.example.com", ClientID: "id", RedirectURL: "https://files.example.com/api/auth/oidc/callback"}.Validate())
}

func TestOIDCAuthExtractIdentity(t *testing.T) {
	t.Parallel()

	a := OIDCAuth{}
	u, groups, err := a.ExtractIdentity(map[string]any{
		"preferred_username": "alice",
		"groups":             []any{"staff", "admins"},
	})
	require.NoError(t, err)
	require.Equal(t, "alice", u)
	require.Equal(t, []string{"staff", "admins"}, groups)

	// Fallback to email then sub
	u, _, err = a.ExtractIdentity(map[string]any{"email": "bob@example.org"})
	require.NoError(t, err)
	require.Equal(t, "bob@example.org", u)

	u, _, err = a.ExtractIdentity(map[string]any{"sub": "user-123"})
	require.NoError(t, err)
	require.Equal(t, "user-123", u)

	// Missing username
	_, _, err = a.ExtractIdentity(map[string]any{})
	require.Error(t, err)
}

func TestOIDCAuthResolveUser(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	stg := &settings.Settings{
		MinimumPasswordLength: settings.DefaultMinimumPasswordLength,
		CreateUserDir:         true,
		UserHomeBasePath:      "/users",
		DirMode:               0750,
		Defaults: settings.UserDefaults{
			Scope: ".",
			Perm:  users.Permissions{Admin: true, Execute: true, Download: true},
		},
	}
	srv := &settings.Server{Root: root}

	t.Run("rejects unknown user when autoCreateUser is false", func(t *testing.T) {
		store := newMemoryUserStore()
		a := OIDCAuth{AutoCreateUser: false}
		_, err := a.ResolveUser(store, stg, srv, "alice", nil)
		require.ErrorIs(t, err, os.ErrPermission)
	})

	t.Run("provisions user with admin group mapping and home dir", func(t *testing.T) {
		store := newMemoryUserStore()
		a := OIDCAuth{
			AutoCreateUser: true,
			AdminGroup:     "fb-admins",
			AllowedGroups:  []string{"fb-users", "fb-admins"},
		}
		u, err := a.ResolveUser(store, stg, srv, "alice", []string{"fb-admins"})
		require.NoError(t, err)
		require.Equal(t, "alice", u.Username)
		require.True(t, u.Perm.Admin)
		require.False(t, u.Perm.Execute)
		require.True(t, u.LockPassword)
		require.DirExists(t, filepath.Join(root, "users", "alice"))

		// Demote when removed from admin group on subsequent login
		u, err = a.ResolveUser(store, stg, srv, "alice", []string{"fb-users"})
		require.NoError(t, err)
		require.False(t, u.Perm.Admin)

		// Reject when not in allowedGroups
		_, err = a.ResolveUser(store, stg, srv, "alice", []string{"other"})
		require.ErrorIs(t, err, os.ErrPermission)
	})
}
