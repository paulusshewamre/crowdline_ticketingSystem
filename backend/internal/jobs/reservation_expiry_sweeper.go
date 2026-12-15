package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"crowdline/backend/internal/repositories"
)

const defaultSweeperBatchSize = 100

// ReservationExpirySweeper periodically transitions overdue ACTIVE reservations to EXPIRED,
// releases held ticket inventory, and expires linked PENDING orders (FR-09, DEC-13, DEC-25, DEC-26).
type ReservationExpirySweeper struct {
	txManager repositories.TransactionManager
	resRepo   repositories.ReservationRepository
	interval  time.Duration
	batchSize int
	logger    *slog.Logger
	now       func() time.Time

	mu      sync.Mutex
	started bool
	waiting bool
	wg      sync.WaitGroup
}

// NewReservationExpirySweeper constructs a ReservationExpirySweeper after validating its dependencies.
func NewReservationExpirySweeper(
	txManager repositories.TransactionManager,
	resRepo repositories.ReservationRepository,
	interval time.Duration,
	batchSize int,
) (*ReservationExpirySweeper, error) {
	if txManager == nil {
		return nil, fmt.Errorf("txManager cannot be nil")
	}
	if resRepo == nil {
		return nil, fmt.Errorf("resRepo cannot be nil")
	}
	if interval <= 0 {
		return nil, fmt.Errorf("interval must be greater than zero")
	}
	if batchSize <= 0 {
		batchSize = defaultSweeperBatchSize
	}

	return &ReservationExpirySweeper{
		txManager: txManager,
		resRepo:   resRepo,
		interval:  interval,
		batchSize: batchSize,
		logger:    slog.Default(),
		now:       time.Now,
	}, nil
}

// SetLogger overrides the structured logger used by the sweeper.
func (s *ReservationExpirySweeper) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

// SetClock overrides the time source (primarily for deterministic testing).
func (s *ReservationExpirySweeper) SetClock(nowFn func() time.Time) {
	if nowFn != nil {
		s.now = nowFn
	}
}

// Start launches the periodic sweeper loop once, performs an immediate initial sweep on startup,
// and tracks the worker goroutine via WaitGroup until ctx is cancelled.
// Calling Start multiple times or after Wait() has begun is a safe no-op.
func (s *ReservationExpirySweeper) Start(ctx context.Context) {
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
				s.logger.Error("initial reservation expiry sweep failed", slog.String("error", err.Error()))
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
					s.logger.Error("reservation expiry sweep failed", slog.String("error", err.Error()))
				}
			}
		}
	}()
}

// Wait blocks until the background sweeper goroutine has exited cleanly.
func (s *ReservationExpirySweeper) Wait() {
	s.mu.Lock()
	s.waiting = true
	s.mu.Unlock()

	s.wg.Wait()
}

// SweepOnce executes a single transactional batch expiration sweep and returns the number of expired holds.
func (s *ReservationExpirySweeper) SweepOnce(ctx context.Context) (int64, error) {
	var expiredCount int64
	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		count, sweepErr := s.resRepo.ExpireOverdueBatch(txCtx, s.now().UTC(), s.batchSize)
		if sweepErr != nil {
			return sweepErr
		}
		expiredCount = count
		return nil
	})
	if err != nil {
		return 0, err
	}

	if expiredCount > 0 {
		s.logger.Info("expired overdue ticket reservations", slog.Int64("expired_count", expiredCount))
	}

	return expiredCount, nil
}
