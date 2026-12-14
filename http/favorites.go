package fbhttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/filebrowser/filebrowser/v2/storage"
)

const (
	maxFavorites    = 100
	maxFavoritePath = 4096
)

// favoritesMu serializes the read-modify-write of a user's list.
var favoritesMu sync.Mutex

var errTooManyFavorites = errors.New("too many favorites")

// reachable reports whether the user can still see the path, and whether it is
// a folder. Stored paths are never trusted: rules and scope may have changed.
func reachable(d *data, path string) (isDir, ok bool) {
	if !d.Check(path) {
		return false, false
	}
	info, err := d.user.Fs.Stat(path)
	if err != nil {
		return false, false
	}
	return info.IsDir(), true
}

func visibleFavorites(d *data, stored []storage.Favorite) []storage.Favorite {
	visible := []storage.Favorite{}
	for _, favorite := range stored {
		if isDir, ok := reachable(d, favorite.Path); ok {
			visible = append(visible, storage.Favorite{Path: favorite.Path, IsDir: isDir})
		}
	}
	return visible
}

var favoritesGetHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	stored, err := d.store.Favorites.Get(d.user.ID)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	return renderJSON(w, r, visibleFavorites(d, stored))
})

// favoritesChange adds (POST) or removes (DELETE) one path and returns the
// updated list.
var favoritesChange = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	var body struct {
		Path string `json:"path"`
	}
	if r.Body == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*maxFavoritePath)).Decode(&body) != nil {
		return http.StatusBadRequest, nil
	}
	if body.Path == "" || len(body.Path) > maxFavoritePath {
		return http.StatusBadRequest, nil
	}
	path := slashClean(body.Path)

	stored, status, err := changeFavorites(d, path, r.Method == http.MethodPost)
	if status != 0 {
		return status, err
	}
	// Rendered outside the lock: a slow client must not stall other accounts.
	return renderJSON(w, r, visibleFavorites(d, stored))
})

func changeFavorites(d *data, path string, add bool) ([]storage.Favorite, int, error) {
	favoritesMu.Lock()
	defer favoritesMu.Unlock()

	stored, err := d.store.Favorites.Get(d.user.ID)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	stored = slices.DeleteFunc(stored, func(f storage.Favorite) bool { return f.Path == path })

	if add {
		isDir, ok := reachable(d, path)
		if !ok || path == "/" {
			return nil, http.StatusNotFound, nil
		}
		// Entries that no longer resolve make room for new ones.
		if len(stored) >= maxFavorites {
			stored = visibleFavorites(d, stored)
		}
		if len(stored) >= maxFavorites {
			return nil, http.StatusConflict, errTooManyFavorites
		}
		stored = append(stored, storage.Favorite{Path: path, IsDir: isDir})
	}

	if err := d.store.Favorites.Save(d.user.ID, stored); err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return stored, 0, nil
}
