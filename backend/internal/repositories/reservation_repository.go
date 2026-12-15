package repositories

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

// GormReservationRepository implements ReservationRepository against PostgreSQL.
// All mutating methods expect the caller to wrap multi-step workflows in
// TransactionManager.WithinTransaction so database.DBFromContext resolves the active tx.
type GormReservationRepository struct {
	db *gorm.DB
}

func NewReservationRepository(db *gorm.DB) *GormReservationRepository {
	return &GormReservationRepository{db: db}
}

func (r *GormReservationRepository) CreateWithItems(
	ctx context.Context,
	reservation *models.Reservation,
	items []models.ReservationItem,
) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(reservation).Error; err != nil {
		return translateEventPGError(err)
	}

	if len(items) > 0 {
		for i := range items {
			items[i].ReservationID = reservation.ID
		}
		if err := db.Create(&items).Error; err != nil {
			return translateEventPGError(err)
		}
		reservation.Items = items
	}

	return nil
}

func (r *GormReservationRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Reservation, error) {
	db := database.DBFromContext(ctx, r.db)
	var res models.Reservation
	err := db.Where("id = ?", id).First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *GormReservationRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Reservation, error) {
	db := database.DBFromContext(ctx, r.db)
	var res models.Reservation
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *GormReservationRepository) GetDetailByID(ctx context.Context, id uuid.UUID) (*models.Reservation, error) {
	db := database.DBFromContext(ctx, r.db)
	var res models.Reservation
	err := db.
		Preload("Event").
		Preload("Items", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("ticket_category_id ASC")
		}).
		Preload("Items.TicketCategory").
		Where("id = ?", id).
		First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *GormReservationRepository) ListItemsByReservationID(
	ctx context.Context,
	reservationID uuid.UUID,
) ([]models.ReservationItem, error) {
	db := database.DBFromContext(ctx, r.db)
	var items []models.ReservationItem
	err := db.Where("reservation_id = ?", reservationID).
		Order("ticket_category_id ASC").
		Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *GormReservationRepository) UpdateStatus(
	ctx context.Context,
	id uuid.UUID,
	status models.ReservationStatus,
) error {
	db := database.DBFromContext(ctx, r.db)
	res := db.Model(&models.Reservation{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     status,
			"updated_at": gorm.Expr("NOW()"),
		})
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// LockCategoriesByIDsForUpdate locks target ticket categories for an event in ascending UUID order
// to guarantee deadlock-free multi-category holds.
func (r *GormReservationRepository) LockCategoriesByIDsForUpdate(
	ctx context.Context,
	eventID uuid.UUID,
	categoryIDs []uuid.UUID,
) ([]models.TicketCategory, error) {
	if len(categoryIDs) == 0 {
		return nil, nil
	}

	sorted := make([]uuid.UUID, len(categoryIDs))
	copy(sorted, categoryIDs)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].String() < sorted[j].String()
	})

	db := database.DBFromContext(ctx, r.db)
	var categories []models.TicketCategory
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("event_id = ? AND id IN ?", eventID, sorted).
		Order("id ASC").
		Find(&categories).Error
	if err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *GormReservationRepository) IncrementReservedQuantity(
	ctx context.Context,
	categoryID uuid.UUID,
	delta int,
) error {
	if delta <= 0 {
		return fmt.Errorf("reserved quantity delta must be positive")
	}

	db := database.DBFromContext(ctx, r.db)
	res := db.Model(&models.TicketCategory{}).
		Where("id = ? AND sold_quantity + reserved_quantity + ? <= total_quantity", categoryID, delta).
		Updates(map[string]any{
			"reserved_quantity": gorm.Expr("reserved_quantity + ?", delta),
			"updated_at":        gorm.Expr("NOW()"),
		})
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.NewError(
			domain.ErrInsufficientInventory,
			"INSUFFICIENT_INVENTORY",
			"Insufficient available tickets for one or more selected categories",
			nil,
		)
	}
	return nil
}

// DecrementReservedQuantity strictly decrements reserved_quantity by delta without silent zero-clamping.
// If reserved_quantity < delta, it fails explicitly so accounting bugs surface immediately.
func (r *GormReservationRepository) DecrementReservedQuantity(
	ctx context.Context,
	categoryID uuid.UUID,
	delta int,
) error {
	if delta <= 0 {
		return fmt.Errorf("reserved quantity delta must be positive")
	}

	db := database.DBFromContext(ctx, r.db)
	res := db.Model(&models.TicketCategory{}).
		Where("id = ? AND reserved_quantity >= ?", categoryID, delta).
		Updates(map[string]any{
			"reserved_quantity": gorm.Expr("reserved_quantity - ?", delta),
			"updated_at":        gorm.Expr("NOW()"),
		})
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("inventory accounting inconsistency: category %s cannot release %d reserved tickets", categoryID, delta)
	}
	return nil
}

// LockAndCheckBlockingOrderForReservation locks any order linked to reservationID in canonical
// orders -> reservations order and reports whether an order prevents cancelling the reservation.
func (r *GormReservationRepository) LockAndCheckBlockingOrderForReservation(
	ctx context.Context,
	reservationID uuid.UUID,
) (bool, error) {
	db := database.DBFromContext(ctx, r.db)
	type orderRow struct {
		ID     uuid.UUID
		Status string
	}
	var rows []orderRow
	if err := db.Raw(
		`SELECT id, status FROM orders WHERE reservation_id = ? ORDER BY id ASC FOR UPDATE`,
		reservationID,
	).Scan(&rows).Error; err != nil {
		return false, err
	}

	for _, row := range rows {
		if row.Status != "CANCELLED" && row.Status != "FAILED" && row.Status != "EXPIRED" {
			return true, nil
		}
	}
	return false, nil
}

// ExpireOverdueBatch participates in the caller's ambient transaction (via database.DBFromContext)
// to transition up to batchSize overdue ACTIVE reservations to EXPIRED, strictly release their
// held ticket_categories.reserved_quantity exact-once, and expire any linked PENDING orders
// while preserving the canonical global lock hierarchy:
// orders -> reservations (FOR UPDATE SKIP LOCKED) -> ticket_categories (id ASC).
func (r *GormReservationRepository) ExpireOverdueBatch(
	ctx context.Context,
	now time.Time,
	batchSize int,
) (int64, error) {
	if batchSize <= 0 {
		batchSize = 100
	}

	db := database.DBFromContext(ctx, r.db)
	if db == nil {
		return 0, fmt.Errorf("reservation repository database is nil")
	}

	// 1. Candidate discovery scan (unlocked read; eligibility is re-verified under row locks below).
	var candidateIDs []uuid.UUID
	if err := db.Raw(
		`SELECT id
		 FROM reservations
		 WHERE status = 'ACTIVE' AND expires_at <= ?
		 ORDER BY expires_at ASC, id ASC
		 LIMIT ?`,
		now.UTC(),
		batchSize,
	).Scan(&candidateIDs).Error; err != nil {
		return 0, err
	}

	if len(candidateIDs) == 0 {
		return 0, nil
	}

	// 2. Lock any linked orders first (canonical hierarchy: orders -> reservations -> ticket_categories ASC).
	var lockedOrderIDs []uuid.UUID
	if err := db.Raw(
		`SELECT id FROM orders WHERE reservation_id IN ? ORDER BY id ASC FOR UPDATE`,
		candidateIDs,
	).Scan(&lockedOrderIDs).Error; err != nil {
		return 0, err
	}

	// 3. Revalidate and lock still-ACTIVE overdue candidate reservations in ascending ID order with SKIP LOCKED.
	var lockedResIDs []uuid.UUID
	if err := db.Raw(
		`SELECT id
		 FROM reservations
		 WHERE id IN ? AND status = 'ACTIVE' AND expires_at <= ?
		 ORDER BY id ASC
		 FOR UPDATE SKIP LOCKED`,
		candidateIDs,
		now.UTC(),
	).Scan(&lockedResIDs).Error; err != nil {
		return 0, err
	}

	if len(lockedResIDs) == 0 {
		return 0, nil
	}

	// 4. Aggregate held quantities per category for the actually-locked reservations in ascending category ID order.
	type catDelta struct {
		TicketCategoryID uuid.UUID
		TotalQty         int64
	}
	var deltas []catDelta
	if err := db.Raw(
		`SELECT ticket_category_id, COALESCE(SUM(quantity), 0)::bigint AS total_qty
		 FROM reservation_items
		 WHERE reservation_id IN ?
		 GROUP BY ticket_category_id
		 ORDER BY ticket_category_id ASC`,
		lockedResIDs,
	).Scan(&deltas).Error; err != nil {
		return 0, err
	}

	if len(deltas) > 0 {
		catIDs := make([]uuid.UUID, 0, len(deltas))
		for _, d := range deltas {
			catIDs = append(catIDs, d.TicketCategoryID)
		}

		var lockedCatIDs []uuid.UUID
		if err := db.Raw(
			`SELECT id FROM ticket_categories WHERE id IN ? ORDER BY id ASC FOR UPDATE`,
			catIDs,
		).Scan(&lockedCatIDs).Error; err != nil {
			return 0, err
		}

		for _, d := range deltas {
			if d.TotalQty <= 0 {
				continue
			}
			updCat := db.Exec(
				`UPDATE ticket_categories
				 SET reserved_quantity = reserved_quantity - ?, updated_at = NOW()
				 WHERE id = ? AND reserved_quantity >= ?`,
				d.TotalQty,
				d.TicketCategoryID,
				d.TotalQty,
			)
			if updCat.Error != nil {
				return 0, updCat.Error
			}
			if updCat.RowsAffected != 1 {
				return 0, fmt.Errorf(
					"inventory accounting inconsistency during expiry sweep: category %s cannot release %d reserved tickets",
					d.TicketCategoryID,
					d.TotalQty,
				)
			}
		}
	}

	// 5. Transition locked reservations to EXPIRED.
	updRes := db.Exec(
		`UPDATE reservations
		 SET status = 'EXPIRED', updated_at = NOW()
		 WHERE id IN ? AND status = 'ACTIVE'`,
		lockedResIDs,
	)
	if updRes.Error != nil {
		return 0, updRes.Error
	}

	// 6. Transition any linked PENDING orders to EXPIRED (FR-10 / DEC-26).
	if len(lockedOrderIDs) > 0 {
		if err := db.Exec(
			`UPDATE orders
			 SET status = 'EXPIRED', updated_at = NOW()
			 WHERE reservation_id IN ? AND status = 'PENDING'`,
			lockedResIDs,
		).Error; err != nil {
			return 0, err
		}
	}

	return updRes.RowsAffected, nil
}
