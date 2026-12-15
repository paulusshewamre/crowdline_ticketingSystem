package jobs

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/models"
)

type stubTxManager struct {
	txCalls atomic.Int64
}

func (s *stubTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	s.txCalls.Add(1)
	return fn(ctx)
}

type stubReservationRepo struct {
	sweepCalls atomic.Int64
	expiredRet int64
	inSweep    chan struct{}
	release    chan struct{}
}

func (s *stubReservationRepo) CreateWithItems(_ context.Context, _ *models.Reservation, _ []models.ReservationItem) error {
	return nil
}
func (s *stubReservationRepo) GetByID(_ context.Context, _ uuid.UUID) (*models.Reservation, error) {
	return nil, nil
}
func (s *stubReservationRepo) GetByIDForUpdate(_ context.Context, _ uuid.UUID) (*models.Reservation, error) {
	return nil, nil
}
func (s *stubReservationRepo) GetDetailByID(_ context.Context, _ uuid.UUID) (*models.Reservation, error) {
	return nil, nil
}
func (s *stubReservationRepo) ListItemsByReservationID(_ context.Context, _ uuid.UUID) ([]models.ReservationItem, error) {
	return nil, nil
}
func (s *stubReservationRepo) UpdateStatus(_ context.Context, _ uuid.UUID, _ models.ReservationStatus) error {
	return nil
}
func (s *stubReservationRepo) LockCategoriesByIDsForUpdate(_ context.Context, _ uuid.UUID, _ []uuid.UUID) ([]models.TicketCategory, error) {
	return nil, nil
}
func (s *stubReservationRepo) IncrementReservedQuantity(_ context.Context, _ uuid.UUID, _ int) error {
	return nil
}
func (s *stubReservationRepo) DecrementReservedQuantity(_ context.Context, _ uuid.UUID, _ int) error {
	return nil
}
func (s *stubReservationRepo) LockAndCheckBlockingOrderForReservation(_ context.Context, _ uuid.UUID) (bool, error) {
	return false, nil
}
func (s *stubReservationRepo) ExpireOverdueBatch(_ context.Context, _ time.Time, _ int) (int64, error) {
	s.sweepCalls.Add(1)
	if s.inSweep != nil {
		select {
		case s.inSweep <- struct{}{}:
		default:
		}
	}
	if s.release != nil {
		<-s.release
	}
	return s.expiredRet, nil
}

func TestReservationExpirySweeperImmediateSweepIdempotentStartAndShutdown(t *testing.T) {
	t.Parallel()

	txMgr := &stubTxManager{}
	repo := &stubReservationRepo{
		expiredRet: 2,
		inSweep:    make(chan struct{}, 1),
		release:    make(chan struct{}),
	}

	sweeper, err := NewReservationExpirySweeper(txMgr, repo, 50*time.Millisecond, 50)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	// Calling Start multiple times must spawn only a single worker goroutine
	sweeper.Start(ctx)
	sweeper.Start(ctx)

	// Immediate initial sweep runs on startup before the first ticker interval
	<-repo.inSweep
	require.Equal(t, int64(1), repo.sweepCalls.Load())

	// Cancel context while initial sweep is still executing, then release and Wait()
	cancel()
	close(repo.release)
	sweeper.Wait()

	// Calling Start after Wait() is a safe no-op
	sweeper.Start(context.Background())
	require.Equal(t, int64(1), repo.sweepCalls.Load())
}
