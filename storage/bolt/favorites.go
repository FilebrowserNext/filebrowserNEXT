package bolt

import (
	"errors"

	"github.com/asdine/storm/v3"

	"github.com/filebrowser/filebrowser/v2/storage"
)

type favoriteRecord struct {
	UserID    uint               `storm:"id"`
	Favorites []storage.Favorite `json:"favorites"`
}

type favoriteBackend struct{ db *storm.DB }

func (s favoriteBackend) Get(userID uint) ([]storage.Favorite, error) {
	record := &favoriteRecord{}
	if err := s.db.One("UserID", userID, record); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return record.Favorites, nil
}

func (s favoriteBackend) Save(userID uint, favorites []storage.Favorite) error {
	return s.db.Save(&favoriteRecord{UserID: userID, Favorites: favorites})
}

func (s favoriteBackend) Delete(userID uint) error {
	err := s.db.DeleteStruct(&favoriteRecord{UserID: userID})
	if errors.Is(err, storm.ErrNotFound) {
		return nil
	}
	return err
}
