package repository

import (
	"testing"
	"time"

	"dyva-fin-be/internal/domain"

	"github.com/google/uuid"
)

func TestInMemoryDraftStore_SaveGetDeleteAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := &inMemoryDraftStore{
		ttl:    2 * time.Hour,
		drafts: make(map[uuid.UUID]domain.ExtractionDraft),
		nowFn:  func() time.Time { return now },
	}

	id := uuid.New()
	store.Save(domain.ExtractionDraft{
		ExtractionID: id,
		ProjectID:    uuid.New(),
		UserID:       uuid.New(),
		Status:       domain.ExtractionStatusProcessing,
	})

	got, ok := store.Get(id)
	if !ok || got.ExtractionID != id {
		t.Fatalf("expected draft to be found, ok=%v", ok)
	}

	// Advance past TTL -> expired draft is not returned
	now = now.Add(3 * time.Hour)
	if _, ok := store.Get(id); ok {
		t.Fatal("expected expired draft to return ok=false")
	}

	// Save another and delete explicitly
	id2 := uuid.New()
	store.Save(domain.ExtractionDraft{
		ExtractionID: id2,
		Status:       domain.ExtractionStatusDone,
	})
	store.Delete(id2)
	if _, ok := store.Get(id2); ok {
		t.Fatal("expected deleted draft to return ok=false")
	}
}
