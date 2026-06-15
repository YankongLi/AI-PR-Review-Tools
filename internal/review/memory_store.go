package review

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu      sync.RWMutex
	reviews map[string]Review
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		reviews: make(map[string]Review),
	}
}

func (s *MemoryStore) Create(_ context.Context, item *Review) (*Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := copyReview(item)
	now := time.Now().UTC()
	if next.ID == "" {
		next.ID = newID("rev")
	}
	if next.Status == "" {
		next.Status = StatusPending
	}
	if next.Findings == nil {
		next.Findings = []Finding{}
	}
	if next.CreatedAt.IsZero() {
		next.CreatedAt = now
	}
	next.UpdatedAt = now

	s.reviews[next.ID] = *next
	return copyReview(next), nil
}

func (s *MemoryStore) Get(_ context.Context, id string) (*Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	item, ok := s.reviews[id]
	if !ok {
		return nil, ErrReviewNotFound
	}
	return copyReview(&item), nil
}

func (s *MemoryStore) List(_ context.Context) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]Review, 0, len(s.reviews))
	for _, item := range s.reviews {
		items = append(items, *copyReview(&item))
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func (s *MemoryStore) Update(_ context.Context, item *Review) (*Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.reviews[item.ID]; !ok {
		return nil, ErrReviewNotFound
	}

	next := copyReview(item)
	next.UpdatedAt = time.Now().UTC()
	if next.Findings == nil {
		next.Findings = []Finding{}
	}

	s.reviews[next.ID] = *next
	return copyReview(next), nil
}

func copyReview(item *Review) *Review {
	if item == nil {
		return &Review{}
	}
	next := *item
	if item.Findings != nil {
		next.Findings = make([]Finding, len(item.Findings))
		copy(next.Findings, item.Findings)
	}
	if item.Skills != nil {
		next.Skills = make([]ReviewSkill, len(item.Skills))
		copy(next.Skills, item.Skills)
	}
	return &next
}

func newID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "_" + time.Now().UTC().Format("20060102150405")
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
