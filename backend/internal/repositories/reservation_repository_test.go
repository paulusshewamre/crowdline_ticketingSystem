package repositories

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

func TestReservationRepository_PostgreSQL(t *testing.T) {
	db := setupEventRepoTestDB(t)
	ctx := context.Background()

	eventRepo := NewEventRepository(db)
	catRepo := NewTicketCategoryRepository(db)
	resRepo := NewReservationRepository(db)
	txMgr := database.NewTransactionManager(db)

	_, orgID := seedApprovedOrganizer(t, db, "res-repo")

	customerID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, full_name, email, password_hash, role, is_active)
		 VALUES (?, 'Customer One', 'cust-res@crowdline.et', 'hash', 'CUSTOMER', TRUE)`,
		customerID,
	).Error)

	now := time.Now().UTC()
	event := &models.Event{
		OrganizerID: orgID,
		Name:        "Addis Jazz Gala",
		Category:    models.EventCategoryConcert,
		Description: "Live concert in Addis Ababa.",
		StartDate:   now.Add(48 * time.Hour),
		Location:    "Millennium Hall",
		Capacity:    100,
	}
	event.Status = models.EventStatusApproved
	event.PublishedAt = &now
	require.NoError(t, eventRepo.Create(ctx, event))

	catVIP := &models.TicketCategory{
		EventID:       event.ID,
		Name:          "VIP",
		Description:   "Front row",
		Price:         "1500.00",
		Currency:      "ETB",
		TotalQuantity: 5,
		IsActive:      true,
	}
	require.NoError(t, catRepo.Create(ctx, catVIP))

	// 1. CreateWithItems rolls back atomically inside WithinTransaction if item insertion fails (no orphan reservation)
	orphanCandidateID := uuid.New()
	err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		return resRepo.CreateWithItems(txCtx, &models.Reservation{
			ID:         orphanCandidateID,
			CustomerID: customerID,
			EventID:    event.ID,
			Status:     models.ReservationStatusActive,
			ExpiresAt:  now.Add(10 * time.Minute),
		}, []models.ReservationItem{
			{
				TicketCategoryID: uuid.New(), // non-existent category -> FK violation
				Quantity:         1,
				UnitPrice:        "1500.00",
			},
		})
	})
	require.Error(t, err)
	_, lookupErr := resRepo.GetByID(ctx, orphanCandidateID)
	require.ErrorIs(t, lookupErr, domain.ErrNotFound)

	// 2. Atomic hold creation + IncrementReservedQuantity enforces chk_ticket_categories_capacity
	res1 := &models.Reservation{
		CustomerID: customerID,
		EventID:    event.ID,
		Status:     models.ReservationStatusActive,
		ExpiresAt:  now.Add(10 * time.Minute),
	}
	err = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := resRepo.LockCategoriesByIDsForUpdate(txCtx, event.ID, []uuid.UUID{catVIP.ID})
		require.NoError(t, lockErr)
		require.Len(t, locked, 1)

		require.NoError(t, resRepo.IncrementReservedQuantity(txCtx, catVIP.ID, 4))
		return resRepo.CreateWithItems(txCtx, res1, []models.ReservationItem{
			{
				TicketCategoryID: catVIP.ID,
				Quantity:         4,
				UnitPrice:        "1500.00",
			},
		})
	})
	require.NoError(t, err)

	// Attempting to hold 2 more (4 + 2 = 6 > 5) fails with ErrInsufficientInventory
	err = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		return resRepo.IncrementReservedQuantity(txCtx, catVIP.ID, 2)
	})
	require.ErrorIs(t, err, domain.ErrInsufficientInventory)

	// 3. Strict DecrementReservedQuantity rejects releasing more than currently reserved (no silent clamping)
	err = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		return resRepo.DecrementReservedQuantity(txCtx, catVIP.ID, 5)
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "inventory accounting inconsistency")

	// 4. GetDetailByID preloads Event and Items with TicketCategory
	detail, err := resRepo.GetDetailByID(ctx, res1.ID)
	require.NoError(t, err)
	require.NotNil(t, detail.Event)
	require.Equal(t, "Addis Jazz Gala", detail.Event.Name)
	require.Len(t, detail.Items, 1)
	require.NotNil(t, detail.Items[0].TicketCategory)
	require.Equal(t, "VIP", detail.Items[0].TicketCategory.Name)

	// 5. True two-connection concurrent sweeper test proving exact-once release across two DB connections
	overdueRes := &models.Reservation{
		CustomerID: customerID,
		EventID:    event.ID,
		Status:     models.ReservationStatusActive,
		ExpiresAt:  now.Add(-2 * time.Minute),
	}
	require.NoError(t, txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		require.NoError(t, resRepo.IncrementReservedQuantity(txCtx, catVIP.ID, 1))
		return resRepo.CreateWithItems(txCtx, overdueRes, []models.ReservationItem{
			{
				TicketCategoryID: catVIP.ID,
				Quantity:         1,
				UnitPrice:        "1500.00",
			},
		})
	}))

	// Link a PENDING order to overdueRes to verify sweeper transitions it to EXPIRED
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, order_number, customer_id, event_id, reservation_id, total_amount, currency, status)
		 VALUES (?, 'ORD-SWEEP-CONC-1', ?, ?, ?, 1500.00, 'ETB', 'PENDING')`,
		uuid.New(), customerID, event.ID, overdueRes.ID,
	).Error)

	var connsReady sync.WaitGroup
	connsReady.Add(2)
	startSweep := make(chan struct{})

	var wg sync.WaitGroup
	counts := make([]int64, 2)
	errs := make([]error, 2)
	pids := make([]int, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
				pid, pidErr := queryBackendPID(txCtx, db)
				if pidErr != nil {
					connsReady.Done()
					return pidErr
				}
				pids[idx] = pid
				connsReady.Done()
				<-startSweep

				expired, sweepErr := resRepo.ExpireOverdueBatch(txCtx, now, 100)
				counts[idx] = expired
				return sweepErr
			})
		}(i)
	}

	connsReady.Wait()
	close(startSweep)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.NotZero(t, pids[0])
	require.NotZero(t, pids[1])
	require.NotEqual(t, pids[0], pids[1], "expected two distinct PostgreSQL backend connections")
	require.Equal(t, int64(1), counts[0]+counts[1], "combined expired count across two concurrent sweepers must be 1")

	// Inventory released exact-once: 4 (from res1) + 1 (overdueRes) - 1 (swept) = 4
	reloadedCat, err := catRepo.GetByIDAndEventID(ctx, catVIP.ID, event.ID)
	require.NoError(t, err)
	require.Equal(t, 4, reloadedCat.ReservedQuantity)

	reloadedOverdue, err := resRepo.GetByID(ctx, overdueRes.ID)
	require.NoError(t, err)
	require.Equal(t, models.ReservationStatusExpired, reloadedOverdue.Status)

	var orderStatus string
	require.NoError(t, db.Raw(`SELECT status FROM orders WHERE reservation_id = ?`, overdueRes.ID).Scan(&orderStatus).Error)
	require.Equal(t, "EXPIRED", orderStatus)
}
