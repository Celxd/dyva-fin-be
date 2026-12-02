package repository

import (
	"sync"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

type inMemoryDraftStore struct {
	mu     sync.RWMutex
	ttl    time.Duration
	drafts map[uuid.UUID]domain.ExtractionDraft
	nowFn  func() time.Time
}

// NewInMemoryDraftStore creates an in-memory DraftStore with a configurable TTL.
func NewInMemoryDraftStore(ttl time.Duration) domain.DraftStore {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &inMemoryDraftStore{
		ttl:    ttl,
		drafts: make(map[uuid.UUID]domain.ExtractionDraft),
		nowFn:  time.Now,
	}
}

func (s *inMemoryDraftStore) Save(draft domain.ExtractionDraft) {
	now := s.nowFn()
	if draft.CreatedAt.IsZero() {
		draft.CreatedAt = now
	}
	if draft.ExpiresAt.IsZero() {
		draft.ExpiresAt = now.Add(s.ttl)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Opportunistically purge expired entries.
	for id, existing := range s.drafts {
		if now.After(existing.ExpiresAt) {
			delete(s.drafts, id)
		}
	}
	s.drafts[draft.ExtractionID] = draft
}

func (s *inMemoryDraftStore) Get(id uuid.UUID) (domain.ExtractionDraft, bool) {
	now := s.nowFn()

	s.mu.RLock()
	draft, ok := s.drafts[id]
	s.mu.RUnlock()
	if !ok {
		return domain.ExtractionDraft{}, false
	}
	if now.After(draft.ExpiresAt) {
		s.mu.Lock()
		delete(s.drafts, id)
		s.mu.Unlock()
		return domain.ExtractionDraft{}, false
	}
	return draft, true
}

func (s *inMemoryDraftStore) Delete(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.drafts, id)
}
