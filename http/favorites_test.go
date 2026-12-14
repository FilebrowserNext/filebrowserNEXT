package fbhttp

import (
	"testing"

	"github.com/spf13/afero"

	"github.com/filebrowser/filebrowser/v2/rules"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/users"
)

func TestVisibleFavoritesFollowsRulesAndDisk(t *testing.T) {
	fs := afero.NewMemMapFs()
	if err := fs.MkdirAll("/docs", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(fs, "/secret.txt", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &data{
		server:   &settings.Server{},
		settings: &settings.Settings{},
		user:     &users.User{Fs: fs, Rules: []rules.Rule{{Path: "/secret.txt"}}},
	}

	got := visibleFavorites(d, []storage.Favorite{{Path: "/docs"}, {Path: "/secret.txt"}, {Path: "/gone"}})

	if len(got) != 1 || got[0].Path != "/docs" || !got[0].IsDir {
		t.Fatalf("unexpected favorites: %+v", got)
	}
}
