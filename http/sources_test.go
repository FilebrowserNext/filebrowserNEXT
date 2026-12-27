package fbhttp

import (
	"context"
	"errors"
	"testing"

	"github.com/spf13/afero"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/users"
)

// The right to rename does not let a user write into another source.
func TestMoveAcrossSourcesNeedsCreate(t *testing.T) {
	t.Parallel()

	fs := files.NewMountFs(files.NewScopedFs(afero.NewOsFs(), t.TempDir()),
		[]files.Mount{{Name: "media", Path: t.TempDir()}}, false)
	if err := afero.WriteFile(fs, "/f", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &data{
		server:   &settings.Server{},
		settings: &settings.Settings{},
		user:     &users.User{Fs: fs, Perm: users.Permissions{Rename: true}},
	}

	err := patchAction(context.Background(), "rename", "/f", "/media/f", d, nil)
	if !errors.Is(err, fberrors.ErrPermissionDenied) {
		t.Fatalf("got %v", err)
	}
}

// Leaving a source deletes from it, which the create right alone must not do.
func TestMoveAcrossSourcesNeedsDelete(t *testing.T) {
	t.Parallel()

	fs := files.NewMountFs(files.NewScopedFs(afero.NewOsFs(), t.TempDir()),
		[]files.Mount{{Name: "media", Path: t.TempDir()}}, false)
	if err := afero.WriteFile(fs, "/media/f", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &data{
		server:   &settings.Server{},
		settings: &settings.Settings{},
		user:     &users.User{Fs: fs, Perm: users.Permissions{Rename: true, Create: true}},
	}

	err := patchAction(context.Background(), "rename", "/media/f", "/f", d, nil)
	if !errors.Is(err, fberrors.ErrPermissionDenied) {
		t.Fatalf("got %v", err)
	}
}
