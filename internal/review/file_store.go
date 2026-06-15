package review

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const DefaultReviewCachePath = "cache/reviews.json"

type FileStore struct {
	*MemoryStore
	path      string
	persistMu sync.Mutex
}

func NewFileStore(path string) (*FileStore, error) {
	if path == "" {
		path = DefaultReviewCachePath
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	store := &FileStore{
		MemoryStore: NewMemoryStore(),
		path:        path,
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *FileStore) Create(ctx context.Context, item *Review) (*Review, error) {
	created, err := s.MemoryStore.Create(ctx, item)
	if err != nil {
		return nil, err
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *FileStore) Update(ctx context.Context, item *Review) (*Review, error) {
	updated, err := s.MemoryStore.Update(ctx, item)
	if err != nil {
		return nil, err
	}
	if err := s.persist(); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *FileStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(data) == 0 {
		return nil
	}

	var items []Review
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.reviews = make(map[string]Review, len(items))
	for _, item := range items {
		if item.ID == "" {
			continue
		}
		if item.Findings == nil {
			item.Findings = []Finding{}
		}
		s.reviews[item.ID] = *copyReview(&item)
	}
	return nil
}

func (s *FileStore) persist() error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	items, err := s.MemoryStore.List(context.Background())
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	temp, err := os.CreateTemp(dir, "reviews-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	encoder := json.NewEncoder(temp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(items); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	return os.Rename(tempPath, s.path)
}

var _ Store = (*FileStore)(nil)
