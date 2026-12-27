package bolt

import (
	"log"
	"slices"

	"github.com/asdine/storm/v3"
	"github.com/filebrowser/filebrowser/v2/files"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/share"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/users"
)

// NewStorage creates a storage.Storage based on Bolt DB.
func NewStorage(db *storm.DB) (*storage.Storage, error) {
	userStore := users.NewStorage(usersBackend{db: db})
	shareStore := share.NewStorage(shareBackend{db: db})
	settingsStore := settings.NewStorage(settingsBackend{db: db})
	authStore := auth.NewStorage(authBackend{db: db}, userStore)
	revocationStore := newRevocationBackend(db)
	mfaStore := mfaBackend{db: db}

	err := save(db, "version", 2)
	if err != nil {
		return nil, err
	}

	userStore.SetMounter(func(user *users.User, followExternalSymlinks bool) error {
		set, err := settingsStore.Get()
		if err != nil {
			return err
		}
		scope := ""
		if base := files.BasePath(user.Fs); base != nil {
			if scope, err = base.RealPath("/"); err != nil {
				return err
			}
		}
		mounts := []files.Mount{}
		for _, source := range set.Sources {
			if !slices.Contains(user.Sources, source.Name) {
				continue
			}
			// A source overlapping the scope would give the same files two names,
			// one of them escaping its read-only flag and its rules.
			if files.Overlap(source.Path, scope) {
				log.Printf("source %q is not mounted for %q: it overlaps their scope", source.Name, user.Username)
				continue
			}
			mounts = append(mounts, files.Mount(source))
		}
		if len(mounts) > 0 {
			user.Fs = files.NewMountFs(user.Fs, mounts, followExternalSymlinks)
		}
		return nil
	})

	return &storage.Storage{
		Auth:       authStore,
		Users:      userStore,
		Share:      shareStore,
		Settings:   settingsStore,
		Revocation: revocationStore,
		MFA:        mfaStore,
		Favorites:  favoriteBackend{db: db},
		APITokens:  apiTokenBackend{db: db},
	}, nil
}
