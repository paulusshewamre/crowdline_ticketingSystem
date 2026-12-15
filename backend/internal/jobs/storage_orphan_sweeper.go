package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"crowdline/backend/internal/repositories"
)

const defaultStorageSweepBatchSize = 500

// StorageOrphanStore abstracts listing aged keys and deleting verified orphan files (§18.2).
type StorageOrphanStore interface {
	ListKeysOlderThan(ctx context.Context, minAge time.Duration) ([]string, error)
	Delete(ctx context.Context, key string) error
}

// StorageOrphanSweeper periodically reconciles UPLOAD_DIR keys older than minAge against
// organizer_documents, event_documents, and event_images, removing unreferenced orphans (§18.2).
type StorageOrphanSweeper struct {
	store     StorageOrphanStore
	keyLookup repositories.StorageKeyLookupRepository
	interval  time.Duration
	minAge    time.Duration
	batchSize int
	logger    *slog.Logger

	mu      sync.Mutex
	started bool
	waiting bool
	wg      sync.WaitGroup
}

// NewStorageOrphanSweeper constructs a StorageOrphanSweeper after validating its dependencies.
func NewStorageOrphanSweeper(
	store StorageOrphanStore,
	keyLookup repositories.StorageKeyLookupRepository,
	interval time.Duration,
	minAge time.Duration,
	batchSize int,
) (*StorageOrphanSweeper, error) {
	if store == nil {
		return nil, fmt.Errorf("store cannot be nil")
	}
	if keyLookup == nil {
		return nil, fmt.Errorf("keyLookup cannot be nil")
	}
	if interval <= 0 {
		return nil, fmt.Errorf("interval must be greater than zero")
	}
	if minAge <= 0 {
		return nil, fmt.Errorf("minAge must be greater than zero")
	}
	if batchSize <= 0 {
		batchSize = defaultStorageSweepBatchSize
	}

	return &StorageOrphanSweeper{
		store:     store,
		keyLookup: keyLookup,
		interval:  interval,
		minAge:    minAge,
		batchSize: batchSize,
		logger:    slog.Default(),
	}, nil
}

// SetLogger overrides the structured logger used by the sweeper.
func (s *StorageOrphanSweeper) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

// Start launches the periodic orphan sweep goroutine once until ctx is cancelled.
func (s *StorageOrphanSweeper) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started || s.waiting {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()

		if ctx.Err() == nil {
			if _, err := s.SweepOnce(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("initial storage orphan sweep failed", slog.String("error", err.Error()))
			}
		}

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := s.SweepOnce(ctx); err != nil && ctx.Err() == nil {
					s.logger.Error("storage orphan sweep failed", slog.String("error", err.Error()))
				}
			}
		}
	}()
}

// Wait blocks until the background sweeper goroutine has exited cleanly.
func (s *StorageOrphanSweeper) Wait() {
	s.mu.Lock()
	s.waiting = true
	s.mu.Unlock()

	s.wg.Wait()
}

// SweepOnce performs one reconciliation pass and returns the count of deleted orphan files.
func (s *StorageOrphanSweeper) SweepOnce(ctx context.Context) (int64, error) {
	candidates, err := s.store.ListKeysOlderThan(ctx, s.minAge)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	var deletedCount int64
	var deleteFailedCount int64

	for start := 0; start < len(candidates); start += s.batchSize {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return deletedCount, ctxErr
		}
		end := start + s.batchSize
		if end > len(candidates) {
			end = len(candidates)
		}
		batch := candidates[start:end]

		referenced, lookupErr := s.keyLookup.FilterExistingKeys(ctx, batch)
		if lookupErr != nil {
			return deletedCount, lookupErr
		}

		for _, key := range batch {
			if _, ok := referenced[key]; ok {
				continue
			}
			if delErr := s.store.Delete(ctx, key); delErr != nil {
				deleteFailedCount++
				continue
			}
			deletedCount++
		}
	}

	if deletedCount > 0 || deleteFailedCount > 0 {
		s.logger.Info(
			"completed orphaned storage key reconciliation",
			slog.Int("scanned_count", len(candidates)),
			slog.Int64("deleted_count", deletedCount),
			slog.Int64("failed_count", deleteFailedCount),
		)
	}

	return deletedCount, nil
}
