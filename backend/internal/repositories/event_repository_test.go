package repositories

import (
	"context"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

func setupEventRepoTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	rawDSN := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(rawDSN) == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL repository integration test")
	}

	parsed, err := url.Parse(rawDSN)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", parsed.Hostname())
	require.Equal(t, "15432", parsed.Port())
	require.Equal(t, "crowdline_isolated_test", strings.TrimPrefix(parsed.Path, "/"))

	db, err := database.Connect(context.Background(), parsed.String(), database.PoolConfig{
		MaxOpenConns:           5,
		MaxIdleConns:           2,
		ConnMaxLifetimeMinutes: 15,
		ConnMaxIdleTimeMinutes: 5,
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	cleanupSQL := []string{
		"DELETE FROM tickets",
		"DELETE FROM commission_records",
		"DELETE FROM commission_rules",
		"DELETE FROM payments",
		"DELETE FROM order_items",
		"DELETE FROM orders",
		"DELETE FROM reservation_items",
		"DELETE FROM reservations",
		"DELETE FROM ticket_categories",
		"DELETE FROM event_images",
		"DELETE FROM event_documents",
		"DELETE FROM events",
		"DELETE FROM organizer_documents",
		"DELETE FROM organizer_profiles",
		"DELETE FROM notifications",
		"DELETE FROM refresh_tokens",
		"DELETE FROM users WHERE id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)",
	}
	for _, stmt := range cleanupSQL {
		require.NoError(t, db.Exec(stmt).Error)
	}

	return db
}

func seedApprovedOrganizer(t *testing.T, db *gorm.DB, suffix string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()

	userID := uuid.New()
	require.NoError(t, db.WithContext(ctx).Exec(
		`INSERT INTO users (id, full_name, email, password_hash, role, is_active)
		 VALUES (?, ?, ?, 'hash', 'ORGANIZER', TRUE)`,
		userID,
		"Organizer "+suffix,
		"org-"+suffix+"@crowdline.et",
	).Error)

	orgID := uuid.New()
	require.NoError(t, db.WithContext(ctx).Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, ?, ?, '+251911000000', 'APPROVED')`,
		orgID,
		userID,
		"Events PLC "+suffix,
		"contact-"+suffix+"@crowdline.et",
	).Error)

	return userID, orgID
}

func TestEventAndCategoryRepositories_PostgreSQL(t *testing.T) {
	db := setupEventRepoTestDB(t)
	ctx := context.Background()

	eventRepo := NewEventRepository(db)
	catRepo := NewTicketCategoryRepository(db)
	imgRepo := NewEventImageRepository(db)
	docRepo := NewEventDocumentRepository(db)
	txMgr := database.NewTransactionManager(db)

	_, orgID := seedApprovedOrganizer(t, db, "repo1")

	event := &models.Event{
		OrganizerID: orgID,
		Name:        "Addis Jazz 100% Live",
		Category:    models.EventCategoryConcert,
		Description: "An unforgettable evening of Ethio-jazz in Addis Ababa.",
		StartDate:   time.Now().UTC().Add(48 * time.Hour),
		Location:    "Millennium Hall",
		Capacity:    100,
	}
	event.Status = models.EventStatusApproved
	now := time.Now().UTC()
	event.PublishedAt = &now
	require.NoError(t, eventRepo.Create(ctx, event))

	// 1. Capacity trigger enforcement (BR-03)
	vip := &models.TicketCategory{
		EventID:       event.ID,
		Name:          "VIP",
		Description:   "Front row lounge access",
		Price:         "2500.00",
		Currency:      "ETB",
		TotalQuantity: 60,
		IsActive:      true,
	}
	require.NoError(t, catRepo.Create(ctx, vip))

	overflow := &models.TicketCategory{
		EventID:       event.ID,
		Name:          "General",
		Description:   "Standard entry",
		Price:         "500.00",
		Currency:      "ETB",
		TotalQuantity: 50,
		IsActive:      true,
	}
	err := catRepo.Create(ctx, overflow)
	require.ErrorIs(t, err, domain.ErrConflict)

	// 2. Image primary atomic switch (uq_event_images_primary)
	img1 := &models.EventImage{
		EventID:    event.ID,
		FileName:   "cover1.png",
		StorageKey: "events/" + event.ID.String() + "/images/1.png",
		MimeType:   "image/png",
		FileSize:   1024,
		IsPrimary:  true,
	}
	img2 := &models.EventImage{
		EventID:    event.ID,
		FileName:   "cover2.png",
		StorageKey: "events/" + event.ID.String() + "/images/2.png",
		MimeType:   "image/png",
		FileSize:   2048,
		IsPrimary:  false,
	}
	require.NoError(t, imgRepo.Create(ctx, img1))
	require.NoError(t, imgRepo.Create(ctx, img2))
	require.NoError(t, imgRepo.SetPrimary(ctx, event.ID, img2.ID))
	// Promote img1 back to primary as well to verify uq_event_images_primary holds regardless of heap tuple order.
	require.NoError(t, imgRepo.SetPrimary(ctx, event.ID, img1.ID))
	require.NoError(t, imgRepo.SetPrimary(ctx, event.ID, img2.ID))

	imgs, err := imgRepo.ListByEventID(ctx, event.ID)
	require.NoError(t, err)
	require.Len(t, imgs, 2)
	require.Equal(t, img2.ID, imgs[0].ID)
	require.True(t, imgs[0].IsPrimary)
	require.False(t, imgs[1].IsPrimary)

	// 3. Document persistence & count
	doc := &models.EventDocument{
		EventID:      event.ID,
		DocumentType: "Venue Permit",
		FileName:     "permit.pdf",
		StorageKey:   "events/" + event.ID.String() + "/docs/permit.pdf",
		MimeType:     "application/pdf",
		FileSize:     4096,
	}
	require.NoError(t, docRepo.Create(ctx, doc))
	docCount, err := docRepo.CountByEventID(ctx, event.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), docCount)

	// 4. Escaped ILIKE wildcard search in ListPublic
	publicRows, total, err := eventRepo.ListPublic(ctx, PublicEventListFilter{
		Query: "100%",
		Page:  1,
		Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, publicRows, 1)
	require.Equal(t, img2.ID, *publicRows[0].PrimaryImageID)
	require.Equal(t, 60, publicRows[0].AvailableTickets)

	// 5. Historical reference check (DEC-31) + SuspendCascade & UnsuspendCascade
	hasRefs, err := catRepo.HasHistoricalReferences(ctx, vip.ID)
	require.NoError(t, err)
	require.False(t, hasRefs)

	customer1 := uuid.New()
	customer2 := uuid.New()
	for idx, cid := range []uuid.UUID{customer1, customer2} {
		require.NoError(t, db.Exec(
			`INSERT INTO users (id, full_name, email, password_hash, role, is_active)
			 VALUES (?, ?, ?, 'hash', 'CUSTOMER', TRUE)`,
			cid,
			"Customer",
			uuid.NewString()+"-"+string(rune('a'+idx))+"@crowdline.et",
		).Error)
	}

	// Seed active reservation (qty 4) + pending order (qty 2) + confirmed order (qty 3: 2 VALID, 1 USED)
	require.NoError(t, db.Exec(
		`UPDATE ticket_categories SET sold_quantity = 3, reserved_quantity = 6 WHERE id = ?`,
		vip.ID,
	).Error)

	activeResID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO reservations (id, customer_id, event_id, status, expires_at)
		 VALUES (?, ?, ?, 'ACTIVE', NOW() + INTERVAL '10 minutes')`,
		activeResID, customer1, event.ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO reservation_items (id, reservation_id, ticket_category_id, quantity, unit_price)
		 VALUES (?, ?, ?, 4, 2500.00)`,
		uuid.New(), activeResID, vip.ID,
	).Error)

	pendingResID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO reservations (id, customer_id, event_id, status, expires_at)
		 VALUES (?, ?, ?, 'ACTIVE', NOW() + INTERVAL '10 minutes')`,
		pendingResID, customer1, event.ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO reservation_items (id, reservation_id, ticket_category_id, quantity, unit_price)
		 VALUES (?, ?, ?, 2, 2500.00)`,
		uuid.New(), pendingResID, vip.ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, order_number, customer_id, event_id, reservation_id, total_amount, currency, status)
		 VALUES (?, 'ORD-PEND-1', ?, ?, ?, 5000.00, 'ETB', 'PENDING')`,
		uuid.New(), customer1, event.ID, pendingResID,
	).Error)

	confirmedResID := uuid.New()
	confirmedOrderID := uuid.New()
	confirmedOrderItemID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO reservations (id, customer_id, event_id, status, expires_at)
		 VALUES (?, ?, ?, 'CONFIRMED', NOW() + INTERVAL '10 minutes')`,
		confirmedResID, customer2, event.ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO orders (id, order_number, customer_id, event_id, reservation_id, total_amount, currency, status)
		 VALUES (?, 'ORD-CONF-1', ?, ?, ?, 7500.00, 'ETB', 'CONFIRMED')`,
		confirmedOrderID, customer2, event.ID, confirmedResID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO order_items (id, order_id, ticket_category_id, quantity, unit_price, line_total)
		 VALUES (?, ?, ?, 3, 2500.00, 7500.00)`,
		confirmedOrderItemID, confirmedOrderID, vip.ID,
	).Error)

	validTicket1 := uuid.New()
	validTicket2 := uuid.New()
	usedTicket := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO tickets (id, ticket_number, order_item_id, ticket_sequence, qr_payload, qr_token_hash, status)
		 VALUES
		   (?, 'TKT-1', ?, 1, 'qr-1', 'hash-1', 'VALID'),
		   (?, 'TKT-2', ?, 2, 'qr-2', 'hash-2', 'VALID'),
		   (?, 'TKT-3', ?, 3, 'qr-3', 'hash-3', 'USED')`,
		validTicket1, confirmedOrderItemID,
		validTicket2, confirmedOrderItemID,
		usedTicket, confirmedOrderItemID,
	).Error)

	hasRefs, err = catRepo.HasHistoricalReferences(ctx, vip.ID)
	require.NoError(t, err)
	require.True(t, hasRefs)

	adminID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, full_name, email, password_hash, role, is_active)
		 VALUES (?, 'Admin', 'admin-repo@crowdline.et', 'hash', 'ADMIN', TRUE)`,
		adminID,
	).Error)

	var suspendRes *SuspensionCascadeResult
	err = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		var sErr error
		suspendRes, sErr = eventRepo.SuspendCascade(txCtx, event.ID, adminID, time.Now().UTC(), "Safety inspection")
		return sErr
	})
	require.NoError(t, err)
	require.Equal(t, models.EventStatusSuspended, suspendRes.Event.Status)
	require.Equal(t, int64(2), suspendRes.CancelledReservations)
	require.Equal(t, int64(1), suspendRes.CancelledOrders)
	require.Equal(t, int64(2), suspendRes.SuspendedTickets)
	require.Len(t, suspendRes.AffectedCustomerIDs, 2)

	reloadedCat, err := catRepo.GetByIDAndEventID(ctx, vip.ID, event.ID)
	require.NoError(t, err)
	require.Equal(t, 0, reloadedCat.ReservedQuantity)

	var unsuspendRes *UnsuspensionCascadeResult
	err = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		var uErr error
		unsuspendRes, uErr = eventRepo.UnsuspendCascade(txCtx, event.ID, adminID, time.Now().UTC(), nil)
		return uErr
	})
	require.NoError(t, err)
	require.Equal(t, models.EventStatusApproved, unsuspendRes.Event.Status)
	require.Equal(t, int64(2), unsuspendRes.RestoredTickets)

	var usedStatus string
	require.NoError(t, db.Raw(`SELECT status FROM tickets WHERE id = ?`, usedTicket).Scan(&usedStatus).Error)
	require.Equal(t, "USED", usedStatus)
}

// queryBackendPID returns the PostgreSQL backend process ID for the connection bound to ctx.
func queryBackendPID(ctx context.Context, fallbackDB *gorm.DB) (int, error) {
	var pid int
	err := database.DBFromContext(ctx, fallbackDB).Raw("SELECT pg_backend_pid()").Scan(&pid).Error
	return pid, err
}

func TestEnforceEventCapacity_TwoConnections_PostgreSQL(t *testing.T) {
	db := setupEventRepoTestDB(t)
	ctx := context.Background()

	eventRepo := NewEventRepository(db)
	catRepo := NewTicketCategoryRepository(db)
	txMgr := database.NewTransactionManager(db)

	_, orgID := seedApprovedOrganizer(t, db, "cap-barrier")

	t.Run("concurrent category creation across two distinct DB connections cannot exceed event capacity", func(t *testing.T) {
		event := &models.Event{
			OrganizerID: orgID,
			Name:        "Capacity Barrier Create Event",
			Category:    models.EventCategoryConcert,
			Description: "Testing two-connection READ COMMITTED capacity trigger.",
			StartDate:   time.Now().UTC().Add(48 * time.Hour),
			Location:    "Addis Ababa",
			Capacity:    100,
		}
		event.Status = models.EventStatusDraft
		require.NoError(t, eventRepo.Create(ctx, event))

		var connsReady sync.WaitGroup
		connsReady.Add(2)
		startRace := make(chan struct{})

		var wg sync.WaitGroup
		errs := make([]error, 2)
		pids := make([]int, 2)

		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
					pid, err := queryBackendPID(txCtx, db)
					if err != nil {
						connsReady.Done()
						return err
					}
					pids[idx] = pid
					connsReady.Done()
					<-startRace

					evLocked, err := eventRepo.GetByIDForUpdate(txCtx, event.ID)
					if err != nil {
						return err
					}
					allocated, err := catRepo.SumAllocatedByEventID(txCtx, event.ID)
					if err != nil {
						return err
					}
					if allocated+60 > int64(evLocked.Capacity) {
						return domain.NewError(domain.ErrConflict, "CAPACITY_EXCEEDED", "exceeds capacity", nil)
					}
					return catRepo.Create(txCtx, &models.TicketCategory{
						EventID:       event.ID,
						Name:          "Tier-" + uuid.NewString()[:8],
						Description:   "Concurrent tier",
						Price:         "500.00",
						Currency:      "ETB",
						TotalQuantity: 60,
						IsActive:      true,
					})
				})
			}(i)
		}

		connsReady.Wait()
		close(startRace)
		wg.Wait()

		require.NotZero(t, pids[0])
		require.NotZero(t, pids[1])
		require.NotEqual(t, pids[0], pids[1], "expected two distinct PostgreSQL backend connections")

		successCount := 0
		conflictCount := 0
		for _, err := range errs {
			if err == nil {
				successCount++
			} else {
				require.ErrorIs(t, err, domain.ErrConflict)
				conflictCount++
			}
		}
		require.Equal(t, 1, successCount)
		require.Equal(t, 1, conflictCount)

		finalAllocated, err := catRepo.SumAllocatedByEventID(ctx, event.ID)
		require.NoError(t, err)
		require.Equal(t, int64(60), finalAllocated)
	})

	t.Run("concurrent category updates across two distinct DB connections cannot exceed event capacity", func(t *testing.T) {
		event := &models.Event{
			OrganizerID: orgID,
			Name:        "Capacity Barrier Update Event",
			Category:    models.EventCategoryConference,
			Description: "Testing concurrent category total_quantity updates.",
			StartDate:   time.Now().UTC().Add(72 * time.Hour),
			Location:    "Science Museum",
			Capacity:    100,
		}
		event.Status = models.EventStatusDraft
		require.NoError(t, eventRepo.Create(ctx, event))

		catA := &models.TicketCategory{
			EventID:       event.ID,
			Name:          "Alpha",
			Description:   "Tier A",
			Price:         "300.00",
			Currency:      "ETB",
			TotalQuantity: 40,
			IsActive:      true,
		}
		catB := &models.TicketCategory{
			EventID:       event.ID,
			Name:          "Beta",
			Description:   "Tier B",
			Price:         "600.00",
			Currency:      "ETB",
			TotalQuantity: 40,
			IsActive:      true,
		}
		require.NoError(t, catRepo.Create(ctx, catA))
		require.NoError(t, catRepo.Create(ctx, catB))

		var connsReady sync.WaitGroup
		connsReady.Add(2)
		startRace := make(chan struct{})

		var wg sync.WaitGroup
		errs := make([]error, 2)
		pids := make([]int, 2)
		targets := []*models.TicketCategory{catA, catB}

		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
					pid, err := queryBackendPID(txCtx, db)
					if err != nil {
						connsReady.Done()
						return err
					}
					pids[idx] = pid
					connsReady.Done()
					<-startRace

					evLocked, err := eventRepo.GetByIDForUpdate(txCtx, event.ID)
					if err != nil {
						return err
					}
					catLocked, err := catRepo.GetByIDAndEventIDForUpdate(txCtx, targets[idx].ID, event.ID)
					if err != nil {
						return err
					}
					allocated, err := catRepo.SumAllocatedByEventID(txCtx, event.ID)
					if err != nil {
						return err
					}
					if allocated-int64(catLocked.TotalQuantity)+60 > int64(evLocked.Capacity) {
						return domain.NewError(domain.ErrConflict, "CAPACITY_EXCEEDED", "exceeds capacity", nil)
					}
					catLocked.TotalQuantity = 60
					_, err = catRepo.Update(txCtx, catLocked)
					return err
				})
			}(i)
		}

		connsReady.Wait()
		close(startRace)
		wg.Wait()

		require.NotZero(t, pids[0])
		require.NotZero(t, pids[1])
		require.NotEqual(t, pids[0], pids[1], "expected two distinct PostgreSQL backend connections")

		successCount := 0
		conflictCount := 0
		for _, err := range errs {
			if err == nil {
				successCount++
			} else {
				require.ErrorIs(t, err, domain.ErrConflict)
				conflictCount++
			}
		}
		require.Equal(t, 1, successCount)
		require.Equal(t, 1, conflictCount)

		finalAllocated, err := catRepo.SumAllocatedByEventID(ctx, event.ID)
		require.NoError(t, err)
		require.Equal(t, int64(100), finalAllocated)
	})

	t.Run("event capacity reduction racing with category creation across two distinct DB connections", func(t *testing.T) {
		event := &models.Event{
			OrganizerID: orgID,
			Name:        "Capacity Reduction Race Event",
			Category:    models.EventCategoryFestival,
			Description: "Testing trg_events_enforce_event_capacity vs trg_ticket_categories_enforce_event_capacity.",
			StartDate:   time.Now().UTC().Add(96 * time.Hour),
			Location:    "Ghion Grounds",
			Capacity:    100,
		}
		event.Status = models.EventStatusDraft
		require.NoError(t, eventRepo.Create(ctx, event))

		require.NoError(t, catRepo.Create(ctx, &models.TicketCategory{
			EventID:       event.ID,
			Name:          "Existing",
			Description:   "Initial 50",
			Price:         "200.00",
			Currency:      "ETB",
			TotalQuantity: 50,
			IsActive:      true,
		}))

		var connsReady sync.WaitGroup
		connsReady.Add(2)
		startRace := make(chan struct{})

		var wg sync.WaitGroup
		var reduceErr, createErr error
		pids := make([]int, 2)

		wg.Add(2)
		go func() {
			defer wg.Done()
			reduceErr = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
				pid, err := queryBackendPID(txCtx, db)
				if err != nil {
					connsReady.Done()
					return err
				}
				pids[0] = pid
				connsReady.Done()
				<-startRace

				evLocked, err := eventRepo.GetByIDForUpdate(txCtx, event.ID)
				if err != nil {
					return err
				}
				allocated, err := catRepo.SumAllocatedByEventID(txCtx, event.ID)
				if err != nil {
					return err
				}
				if int64(70) < allocated {
					return domain.NewError(domain.ErrConflict, "CAPACITY_EXCEEDED", "below allocated", nil)
				}
				evLocked.Capacity = 70
				_, err = eventRepo.Update(txCtx, evLocked)
				return err
			})
		}()

		go func() {
			defer wg.Done()
			createErr = txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
				pid, err := queryBackendPID(txCtx, db)
				if err != nil {
					connsReady.Done()
					return err
				}
				pids[1] = pid
				connsReady.Done()
				<-startRace

				evLocked, err := eventRepo.GetByIDForUpdate(txCtx, event.ID)
				if err != nil {
					return err
				}
				allocated, err := catRepo.SumAllocatedByEventID(txCtx, event.ID)
				if err != nil {
					return err
				}
				if allocated+40 > int64(evLocked.Capacity) {
					return domain.NewError(domain.ErrConflict, "CAPACITY_EXCEEDED", "exceeds capacity", nil)
				}
				return catRepo.Create(txCtx, &models.TicketCategory{
					EventID:       event.ID,
					Name:          "Second",
					Description:   "Additional 40",
					Price:         "350.00",
					Currency:      "ETB",
					TotalQuantity: 40,
					IsActive:      true,
				})
			})
		}()

		connsReady.Wait()
		close(startRace)
		wg.Wait()

		require.NotZero(t, pids[0])
		require.NotZero(t, pids[1])
		require.NotEqual(t, pids[0], pids[1], "expected two distinct PostgreSQL backend connections")

		require.True(t, (reduceErr == nil) != (createErr == nil), "expected exactly one winner: reduceErr=%v createErr=%v", reduceErr, createErr)
		if reduceErr != nil {
			require.ErrorIs(t, reduceErr, domain.ErrConflict)
		}
		if createErr != nil {
			require.ErrorIs(t, createErr, domain.ErrConflict)
		}

		finalEv, err := eventRepo.GetByID(ctx, event.ID)
		require.NoError(t, err)
		finalAllocated, err := catRepo.SumAllocatedByEventID(ctx, event.ID)
		require.NoError(t, err)
		require.LessOrEqual(t, finalAllocated, int64(finalEv.Capacity))
	})
}
