package jobs

import (
	"context"
	"sync"
	"testing"
	"time"
)

type stubOrphanStore struct {
	mu       sync.Mutex
	agedKeys []string
	deleted  []string
}

func (s *stubOrphanStore) ListKeysOlderThan(_ context.Context, _ time.Duration) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := append([]string(nil), s.agedKeys...)
	return cp, nil
}

func (s *stubOrphanStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, key)
	return nil
}

type stubKeyLookup struct {
	referenced map[string]struct{}
	batches    [][]string
}

func (l *stubKeyLookup) FilterExistingKeys(_ context.Context, keys []string) (map[string]struct{}, error) {
	l.batches = append(l.batches, append([]string(nil), keys...))
	out := make(map[string]struct{})
	for _, k := range keys {
		if _, ok := l.referenced[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out, nil
}

func TestStorageOrphanSweeperDeletesOnlyUnreferencedKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store := &stubOrphanStore{
		agedKeys: []string{"doc-1.pdf", "orphan-a.pdf", "img-1.png", "orphan-b.jpg"},
	}
	lookup := &stubKeyLookup{
		referenced: map[string]struct{}{
			"doc-1.pdf": {},
			"img-1.png": {},
		},
	}

	sweeper, err := NewStorageOrphanSweeper(store, lookup, 10*time.Millisecond, 24*time.Hour, 2)
	if err != nil {
		t.Fatalf("NewStorageOrphanSweeper: %v", err)
	}

	deleted, err := sweeper.SweepOnce(ctx)
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 deleted orphans, got %d", deleted)
	}
	if len(lookup.batches) != 2 {
		t.Fatalf("expected 2 batches of size 2, got %d", len(lookup.batches))
	}
	if len(store.deleted) != 2 || store.deleted[0] != "orphan-a.pdf" || store.deleted[1] != "orphan-b.jpg" {
		t.Fatalf("unexpected deleted keys: %v", store.deleted)
	}
}
