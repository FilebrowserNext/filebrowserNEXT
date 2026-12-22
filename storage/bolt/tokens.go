package bolt

import (
	"errors"
	"sort"
	"time"

	"github.com/asdine/storm/v3"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/storage"
)

// apiTokenRecord is the BoltDB/Storm persistence model. Unlike storage.APIToken,
// TokenHash does NOT carry json:"-" because Storm uses encoding/json by default.
type apiTokenRecord struct {
	ID         string     `storm:"id"`
	UserID     uint       `storm:"index"`
	Name       string
	TokenHash  string     `storm:"unique"`
	Prefix     string
	Scopes     []string
	CreatedAt  time.Time
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
}

func toAPITokenRecord(t *storage.APIToken) *apiTokenRecord {
	return &apiTokenRecord{
		ID:         t.ID,
		UserID:     t.UserID,
		Name:       t.Name,
		TokenHash:  t.TokenHash,
		Prefix:     t.Prefix,
		Scopes:     t.Scopes,
		CreatedAt:  t.CreatedAt,
		ExpiresAt:  t.ExpiresAt,
		LastUsedAt: t.LastUsedAt,
	}
}

func fromAPITokenRecord(r *apiTokenRecord) *storage.APIToken {
	return &storage.APIToken{
		ID:         r.ID,
		UserID:     r.UserID,
		Name:       r.Name,
		TokenHash:  r.TokenHash,
		Prefix:     r.Prefix,
		Scopes:     r.Scopes,
		CreatedAt:  r.CreatedAt,
		ExpiresAt:  r.ExpiresAt,
		LastUsedAt: r.LastUsedAt,
	}
}

type apiTokenBackend struct{ db *storm.DB }

func (s apiTokenBackend) Create(token *storage.APIToken) error {
	return s.db.Save(toAPITokenRecord(token))
}

func (s apiTokenBackend) GetByHash(hash string) (*storage.APIToken, error) {
	record := &apiTokenRecord{}
	if err := s.db.One("TokenHash", hash, record); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fberrors.ErrNotExist
		}
		return nil, err
	}
	return fromAPITokenRecord(record), nil
}

func (s apiTokenBackend) GetByID(id string) (*storage.APIToken, error) {
	record := &apiTokenRecord{}
	if err := s.db.One("ID", id, record); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return nil, fberrors.ErrNotExist
		}
		return nil, err
	}
	return fromAPITokenRecord(record), nil
}

func (s apiTokenBackend) ListByUser(userID uint) ([]*storage.APIToken, error) {
	var records []*apiTokenRecord
	if err := s.db.Find("UserID", userID, &records); err != nil {
		if errors.Is(err, storm.ErrNotFound) {
			return []*storage.APIToken{}, nil
		}
		return nil, err
	}
	tokens := make([]*storage.APIToken, 0, len(records))
	for _, r := range records {
		tokens = append(tokens, fromAPITokenRecord(r))
	}
	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].CreatedAt.After(tokens[j].CreatedAt)
	})
	return tokens, nil
}

func (s apiTokenBackend) UpdateLastUsed(id string, at time.Time) error {
	err := s.db.UpdateField(&apiTokenRecord{ID: id}, "LastUsedAt", &at)
	if errors.Is(err, storm.ErrNotFound) {
		return nil
	}
	return err
}

func (s apiTokenBackend) Delete(id string) error {
	err := s.db.DeleteStruct(&apiTokenRecord{ID: id})
	if errors.Is(err, storm.ErrNotFound) {
		return nil
	}
	return err
}

func (s apiTokenBackend) DeleteByUser(userID uint) error {
	tokens, err := s.ListByUser(userID)
	if err != nil {
		return err
	}
	for _, token := range tokens {
		if err := s.Delete(token.ID); err != nil {
			return err
		}
	}
	return nil
}
