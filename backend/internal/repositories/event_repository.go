package repositories

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

// GormEventRepository implements EventRepository against PostgreSQL.
type GormEventRepository struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) *GormEventRepository {
	return &GormEventRepository{db: db}
}

func (r *GormEventRepository) Create(ctx context.Context, event *models.Event) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(event).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GormEventRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	var event models.Event
	if err := db.Where("id = ?", id).First(&event).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &event, nil
}

func (r *GormEventRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	var event models.Event
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&event).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &event, nil
}

func (r *GormEventRepository) GetByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	var event models.Event
	if err := db.Where("id = ? AND organizer_id = ?", id, organizerID).First(&event).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &event, nil
}

func (r *GormEventRepository) GetByIDAndOrganizerIDForUpdate(ctx context.Context, id, organizerID uuid.UUID) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	var event models.Event
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND organizer_id = ?", id, organizerID).
		First(&event).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &event, nil
}

func (r *GormEventRepository) Update(ctx context.Context, event *models.Event) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Save(event).Error; err != nil {
		return nil, translateEventPGError(err)
	}
	return r.GetByID(ctx, event.ID)
}

type publicEventRow struct {
	models.Event
	OrgID            uuid.UUID  `gorm:"column:org_id"`
	OrgName          string     `gorm:"column:org_name"`
	StartingPrice    *string    `gorm:"column:starting_price"`
	Currency         string     `gorm:"column:currency"`
	AvailableTickets int        `gorm:"column:available_tickets"`
	PrimaryImageID   *uuid.UUID `gorm:"column:primary_image_id"`
}

func (r *GormEventRepository) ListPublic(ctx context.Context, filter PublicEventListFilter) ([]PublicEventRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	db := database.DBFromContext(ctx, r.db)
	baseQuery := db.Table("events").
		Joins("JOIN organizer_profiles ON organizer_profiles.id = events.organizer_id").
		Where("events.status = ?", models.EventStatusApproved)

	if filter.Category != nil {
		baseQuery = baseQuery.Where("events.category = ?", *filter.Category)
	}
	if filter.DateFrom != nil {
		baseQuery = baseQuery.Where("events.start_date >= ?", *filter.DateFrom)
	}
	if filter.DateTo != nil {
		baseQuery = baseQuery.Where("events.start_date <= ?", *filter.DateTo)
	}
	if loc := strings.TrimSpace(filter.Location); loc != "" {
		pattern := "%" + escapeLike(loc) + "%"
		baseQuery = baseQuery.Where(`events.location ILIKE ? ESCAPE '\'`, pattern)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		baseQuery = baseQuery.Where(
			`(events.name ILIKE ? ESCAPE '\'
			  OR events.description ILIKE ? ESCAPE '\'
			  OR events.location ILIKE ? ESCAPE '\'
			  OR events.category::text ILIKE ? ESCAPE '\'
			  OR organizer_profiles.organization_name ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern, pattern,
		)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []publicEventRow
	err = baseQuery.
		Select(`
			events.*,
			organizer_profiles.id AS org_id,
			organizer_profiles.organization_name AS org_name,
			cat_agg.starting_price AS starting_price,
			COALESCE(cat_agg.currency, '') AS currency,
			COALESCE(cat_agg.available_tickets, 0) AS available_tickets,
			img_primary.primary_image_id AS primary_image_id
		`).
		Joins(`LEFT JOIN (
			SELECT
				event_id,
				MIN(price)::text AS starting_price,
				COALESCE(MIN(currency), '') AS currency,
				COALESCE(SUM(GREATEST(total_quantity - sold_quantity - reserved_quantity, 0)), 0)::int AS available_tickets
			FROM ticket_categories
			WHERE is_active = TRUE
			GROUP BY event_id
		) cat_agg ON cat_agg.event_id = events.id`).
		Joins(`LEFT JOIN (
			SELECT DISTINCT ON (event_id)
				event_id,
				id AS primary_image_id
			FROM event_images
			WHERE is_primary = TRUE
			ORDER BY event_id, uploaded_at ASC, id ASC
		) img_primary ON img_primary.event_id = events.id`).
		Order("events.start_date ASC, events.created_at DESC, events.id ASC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	records := make([]PublicEventRecord, 0, len(rows))
	for i := range rows {
		records = append(records, PublicEventRecord{
			Event:            rows[i].Event,
			OrganizerID:      rows[i].OrgID,
			OrganizerName:    rows[i].OrgName,
			StartingPrice:    rows[i].StartingPrice,
			Currency:         rows[i].Currency,
			AvailableTickets: rows[i].AvailableTickets,
			PrimaryImageID:   rows[i].PrimaryImageID,
		})
	}
	return records, total, nil
}

func (r *GormEventRepository) GetPublicDetailByID(ctx context.Context, id uuid.UUID) (*PublicEventRecord, error) {
	db := database.DBFromContext(ctx, r.db)
	var row publicEventRow
	res := db.Table("events").
		Select(`
			events.*,
			organizer_profiles.id AS org_id,
			organizer_profiles.organization_name AS org_name,
			cat_agg.starting_price AS starting_price,
			COALESCE(cat_agg.currency, '') AS currency,
			COALESCE(cat_agg.available_tickets, 0) AS available_tickets,
			img_primary.primary_image_id AS primary_image_id
		`).
		Joins("JOIN organizer_profiles ON organizer_profiles.id = events.organizer_id").
		Joins(`LEFT JOIN (
			SELECT
				event_id,
				MIN(price)::text AS starting_price,
				COALESCE(MIN(currency), '') AS currency,
				COALESCE(SUM(GREATEST(total_quantity - sold_quantity - reserved_quantity, 0)), 0)::int AS available_tickets
			FROM ticket_categories
			WHERE is_active = TRUE
			GROUP BY event_id
		) cat_agg ON cat_agg.event_id = events.id`).
		Joins(`LEFT JOIN (
			SELECT DISTINCT ON (event_id)
				event_id,
				id AS primary_image_id
			FROM event_images
			WHERE is_primary = TRUE
			ORDER BY event_id, uploaded_at ASC, id ASC
		) img_primary ON img_primary.event_id = events.id`).
		Where("events.id = ? AND events.status = ?", id, models.EventStatusApproved).
		Limit(1).
		Find(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}

	return &PublicEventRecord{
		Event:            row.Event,
		OrganizerID:      row.OrgID,
		OrganizerName:    row.OrgName,
		StartingPrice:    row.StartingPrice,
		Currency:         row.Currency,
		AvailableTickets: row.AvailableTickets,
		PrimaryImageID:   row.PrimaryImageID,
	}, nil
}

type organizerEventRow struct {
	models.Event
	AllocatedQuantity int  `gorm:"column:allocated_quantity"`
	HasSalesOrHolds   bool `gorm:"column:has_sales_or_holds"`
}

func (r *GormEventRepository) ListByOrganizerID(ctx context.Context, organizerID uuid.UUID, filter OrganizerEventListFilter) ([]OrganizerEventListRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	db := database.DBFromContext(ctx, r.db)
	baseQuery := db.Table("events").Where("events.organizer_id = ?", organizerID)

	if filter.Status != nil {
		baseQuery = baseQuery.Where("events.status = ?", *filter.Status)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		baseQuery = baseQuery.Where(
			`(events.name ILIKE ? ESCAPE '\'
			  OR events.location ILIKE ? ESCAPE '\'
			  OR events.category::text ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern,
		)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []organizerEventRow
	err = baseQuery.
		Select(`
			events.*,
			COALESCE(cat_totals.allocated_quantity, 0) AS allocated_quantity,
			COALESCE(cat_totals.has_sales_or_holds, FALSE) AS has_sales_or_holds
		`).
		Joins(`LEFT JOIN (
			SELECT
				event_id,
				COALESCE(SUM(total_quantity), 0)::int AS allocated_quantity,
				(COALESCE(SUM(sold_quantity + reserved_quantity), 0) > 0) AS has_sales_or_holds
			FROM ticket_categories
			GROUP BY event_id
		) cat_totals ON cat_totals.event_id = events.id`).
		Order("events.created_at DESC, events.id ASC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	records := make([]OrganizerEventListRecord, 0, len(rows))
	for i := range rows {
		records = append(records, OrganizerEventListRecord{
			Event:             rows[i].Event,
			AllocatedQuantity: rows[i].AllocatedQuantity,
			HasSalesOrHolds:   rows[i].HasSalesOrHolds,
		})
	}
	return records, total, nil
}

type adminEventRow struct {
	models.Event
	AllocatedQuantity       int                   `gorm:"column:allocated_quantity"`
	HasSalesOrHolds         bool                  `gorm:"column:has_sales_or_holds"`
	OrganizerUserID         uuid.UUID             `gorm:"column:organizer_user_id"`
	OrganizerName           string                `gorm:"column:organizer_name"`
	OrganizerApprovalStatus models.ApprovalStatus `gorm:"column:organizer_approval_status"`
	OrganizerContactEmail   string                `gorm:"column:organizer_contact_email"`
}

func (r *GormEventRepository) ListAdmin(ctx context.Context, filter AdminEventListFilter) ([]AdminEventListRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	db := database.DBFromContext(ctx, r.db)
	baseQuery := db.Table("events").
		Joins("JOIN organizer_profiles ON organizer_profiles.id = events.organizer_id")

	if filter.Status != nil {
		baseQuery = baseQuery.Where("events.status = ?", *filter.Status)
	}
	if filter.OrganizerID != nil {
		baseQuery = baseQuery.Where("events.organizer_id = ?", *filter.OrganizerID)
	}
	if filter.Category != nil {
		baseQuery = baseQuery.Where("events.category = ?", *filter.Category)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		baseQuery = baseQuery.Where(
			`(events.name ILIKE ? ESCAPE '\'
			  OR events.location ILIKE ? ESCAPE '\'
			  OR organizer_profiles.organization_name ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern,
		)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []adminEventRow
	err = baseQuery.
		Select(`
			events.*,
			COALESCE(cat_totals.allocated_quantity, 0) AS allocated_quantity,
			COALESCE(cat_totals.has_sales_or_holds, FALSE) AS has_sales_or_holds,
			organizer_profiles.user_id AS organizer_user_id,
			organizer_profiles.organization_name AS organizer_name,
			organizer_profiles.approval_status AS organizer_approval_status,
			organizer_profiles.contact_email AS organizer_contact_email
		`).
		Joins(`LEFT JOIN (
			SELECT
				event_id,
				COALESCE(SUM(total_quantity), 0)::int AS allocated_quantity,
				(COALESCE(SUM(sold_quantity + reserved_quantity), 0) > 0) AS has_sales_or_holds
			FROM ticket_categories
			GROUP BY event_id
		) cat_totals ON cat_totals.event_id = events.id`).
		Order(`
			CASE
				WHEN events.status = 'PENDING_REVIEW' THEN 0
				WHEN events.status = 'CHANGES_REQUESTED' THEN 1
				ELSE 2
			END ASC,
			events.created_at DESC,
			events.id ASC
		`).
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	records := make([]AdminEventListRecord, 0, len(rows))
	for i := range rows {
		records = append(records, AdminEventListRecord{
			Event:                   rows[i].Event,
			AllocatedQuantity:       rows[i].AllocatedQuantity,
			HasSalesOrHolds:         rows[i].HasSalesOrHolds,
			OrganizerUserID:         rows[i].OrganizerUserID,
			OrganizerName:           rows[i].OrganizerName,
			OrganizerApprovalStatus: rows[i].OrganizerApprovalStatus,
			OrganizerContactEmail:   rows[i].OrganizerContactEmail,
		})
	}
	return records, total, nil
}

func (r *GormEventRepository) GetAdminDetailByID(ctx context.Context, id uuid.UUID) (*AdminEventListRecord, error) {
	db := database.DBFromContext(ctx, r.db)
	var row adminEventRow
	res := db.Table("events").
		Select(`
			events.*,
			COALESCE(cat_totals.allocated_quantity, 0) AS allocated_quantity,
			COALESCE(cat_totals.has_sales_or_holds, FALSE) AS has_sales_or_holds,
			organizer_profiles.user_id AS organizer_user_id,
			organizer_profiles.organization_name AS organizer_name,
			organizer_profiles.approval_status AS organizer_approval_status,
			organizer_profiles.contact_email AS organizer_contact_email
		`).
		Joins("JOIN organizer_profiles ON organizer_profiles.id = events.organizer_id").
		Joins(`LEFT JOIN (
			SELECT
				event_id,
				COALESCE(SUM(total_quantity), 0)::int AS allocated_quantity,
				(COALESCE(SUM(sold_quantity + reserved_quantity), 0) > 0) AS has_sales_or_holds
			FROM ticket_categories
			GROUP BY event_id
		) cat_totals ON cat_totals.event_id = events.id`).
		Where("events.id = ?", id).
		Limit(1).
		Find(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}

	return &AdminEventListRecord{
		Event:                   row.Event,
		AllocatedQuantity:       row.AllocatedQuantity,
		HasSalesOrHolds:         row.HasSalesOrHolds,
		OrganizerUserID:         row.OrganizerUserID,
		OrganizerName:           row.OrganizerName,
		OrganizerApprovalStatus: row.OrganizerApprovalStatus,
		OrganizerContactEmail:   row.OrganizerContactEmail,
	}, nil
}

func (r *GormEventRepository) UpdateReviewDecision(
	ctx context.Context,
	id uuid.UUID,
	status models.EventStatus,
	reviewComments *string,
	reviewedBy uuid.UUID,
	reviewedAt time.Time,
	publishedAt *time.Time,
) (*models.Event, error) {
	db := database.DBFromContext(ctx, r.db)
	updates := map[string]any{
		"status":          status,
		"review_comments": reviewComments,
		"reviewed_by":     reviewedBy,
		"reviewed_at":     reviewedAt,
	}
	if publishedAt != nil {
		updates["published_at"] = gorm.Expr("COALESCE(published_at, ?)", *publishedAt)
	}

	res := db.Model(&models.Event{}).
		Where("id = ?", id).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetByID(ctx, id)
}

type lockedOrderRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	CustomerID uuid.UUID `gorm:"column:customer_id"`
	Status     string    `gorm:"column:status"`
}

type lockedReservationRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	CustomerID uuid.UUID `gorm:"column:customer_id"`
	Status     string    `gorm:"column:status"`
}

type releasedReservationQtyRow struct {
	TicketCategoryID uuid.UUID `gorm:"column:ticket_category_id"`
	ReleasedQty      int       `gorm:"column:released_qty"`
}

type lockedTicketCategoryRow struct {
	ID               uuid.UUID `gorm:"column:id"`
	ReservedQuantity int       `gorm:"column:reserved_quantity"`
}

type lockedTicketRow struct {
	ID uuid.UUID `gorm:"column:id"`
}

// SuspendCascade atomically transitions an event to SUSPENDED and cascades in canonical lock order:
// events -> orders -> reservations -> ticket_categories (id ASC) -> tickets (id ASC).
func (r *GormEventRepository) SuspendCascade(
	ctx context.Context,
	id uuid.UUID,
	suspendedBy uuid.UUID,
	suspendedAt time.Time,
	reason string,
) (*SuspensionCascadeResult, error) {
	db := database.DBFromContext(ctx, r.db)

	if _, err := r.GetByIDForUpdate(ctx, id); err != nil {
		return nil, err
	}

	if err := db.Model(&models.Event{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":            models.EventStatusSuspended,
			"suspended_by":      suspendedBy,
			"suspended_at":      suspendedAt,
			"suspension_reason": reason,
		}).Error; err != nil {
		return nil, err
	}

	// 1. Lock orders for event in id ASC order
	var orders []lockedOrderRow
	if err := db.Raw(
		`SELECT id, customer_id, status FROM orders WHERE event_id = ? ORDER BY id ASC FOR UPDATE`,
		id,
	).Scan(&orders).Error; err != nil {
		return nil, err
	}

	affectedCustomers := make(map[uuid.UUID]struct{})
	pendingOrderIDs := make([]uuid.UUID, 0)
	confirmedOrderIDs := make([]uuid.UUID, 0)
	for _, ord := range orders {
		switch ord.Status {
		case "PENDING":
			pendingOrderIDs = append(pendingOrderIDs, ord.ID)
			affectedCustomers[ord.CustomerID] = struct{}{}
		case "CONFIRMED":
			confirmedOrderIDs = append(confirmedOrderIDs, ord.ID)
			affectedCustomers[ord.CustomerID] = struct{}{}
		}
	}

	var cancelledOrders int64
	if len(pendingOrderIDs) > 0 {
		res := db.Exec(
			`UPDATE orders SET status = 'CANCELLED', updated_at = NOW() WHERE id IN ?`,
			pendingOrderIDs,
		)
		if res.Error != nil {
			return nil, res.Error
		}
		cancelledOrders = res.RowsAffected
	}

	// 2. Lock reservations for event in id ASC order
	var reservations []lockedReservationRow
	if err := db.Raw(
		`SELECT id, customer_id, status FROM reservations WHERE event_id = ? ORDER BY id ASC FOR UPDATE`,
		id,
	).Scan(&reservations).Error; err != nil {
		return nil, err
	}

	activeReservationIDs := make([]uuid.UUID, 0)
	for _, resv := range reservations {
		if resv.Status == "ACTIVE" {
			activeReservationIDs = append(activeReservationIDs, resv.ID)
			affectedCustomers[resv.CustomerID] = struct{}{}
		}
	}

	var cancelledReservations int64
	releasedByCategory := make(map[uuid.UUID]int)
	if len(activeReservationIDs) > 0 {
		var relRows []releasedReservationQtyRow
		if err := db.Raw(
			`SELECT ticket_category_id, COALESCE(SUM(quantity), 0)::int AS released_qty
			 FROM reservation_items
			 WHERE reservation_id IN ?
			 GROUP BY ticket_category_id`,
			activeReservationIDs,
		).Scan(&relRows).Error; err != nil {
			return nil, err
		}
		for _, rr := range relRows {
			releasedByCategory[rr.TicketCategoryID] = rr.ReleasedQty
		}

		res := db.Exec(
			`UPDATE reservations SET status = 'CANCELLED', updated_at = NOW() WHERE id IN ?`,
			activeReservationIDs,
		)
		if res.Error != nil {
			return nil, res.Error
		}
		cancelledReservations = res.RowsAffected
	}

	// 3. Lock ticket_categories in id ASC order and release reserved_quantity
	var categories []lockedTicketCategoryRow
	if err := db.Raw(
		`SELECT id, reserved_quantity FROM ticket_categories WHERE event_id = ? ORDER BY id ASC FOR UPDATE`,
		id,
	).Scan(&categories).Error; err != nil {
		return nil, err
	}

	for _, cat := range categories {
		delta := releasedByCategory[cat.ID]
		if delta <= 0 {
			continue
		}
		if err := db.Exec(
			`UPDATE ticket_categories
			 SET reserved_quantity = GREATEST(0, reserved_quantity - ?), updated_at = NOW()
			 WHERE id = ?`,
			delta,
			cat.ID,
		).Error; err != nil {
			return nil, err
		}
	}

	// 4. Lock VALID tickets on CONFIRMED orders in id ASC order and transition to SUSPENDED
	var suspendedTickets int64
	if len(confirmedOrderIDs) > 0 {
		var ticketRows []lockedTicketRow
		if err := db.Raw(
			`SELECT t.id
			 FROM tickets t
			 JOIN order_items oi ON oi.id = t.order_item_id
			 WHERE oi.order_id IN ? AND t.status = 'VALID'
			 ORDER BY t.id ASC
			 FOR UPDATE OF t`,
			confirmedOrderIDs,
		).Scan(&ticketRows).Error; err != nil {
			return nil, err
		}

		if len(ticketRows) > 0 {
			ticketIDs := make([]uuid.UUID, 0, len(ticketRows))
			for _, tr := range ticketRows {
				ticketIDs = append(ticketIDs, tr.ID)
			}
			res := db.Exec(
				`UPDATE tickets SET status = 'SUSPENDED' WHERE id IN ?`,
				ticketIDs,
			)
			if res.Error != nil {
				return nil, res.Error
			}
			suspendedTickets = res.RowsAffected
		}
	}

	updatedEvent, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	customerIDs := make([]uuid.UUID, 0, len(affectedCustomers))
	for custID := range affectedCustomers {
		customerIDs = append(customerIDs, custID)
	}
	sort.Slice(customerIDs, func(i, j int) bool {
		return customerIDs[i].String() < customerIDs[j].String()
	})

	return &SuspensionCascadeResult{
		Event:                 updatedEvent,
		CancelledReservations: cancelledReservations,
		CancelledOrders:       cancelledOrders,
		SuspendedTickets:      suspendedTickets,
		AffectedCustomerIDs:   customerIDs,
	}, nil
}

// UnsuspendCascade atomically reinstates a SUSPENDED event to APPROVED and restores only SUSPENDED tickets
// belonging to CONFIRMED orders back to VALID in canonical lock order (events -> orders -> tickets).
func (r *GormEventRepository) UnsuspendCascade(
	ctx context.Context,
	id uuid.UUID,
	reviewedBy uuid.UUID,
	reviewedAt time.Time,
	comments *string,
) (*UnsuspensionCascadeResult, error) {
	db := database.DBFromContext(ctx, r.db)

	if _, err := r.GetByIDForUpdate(ctx, id); err != nil {
		return nil, err
	}

	updates := map[string]any{
		"status":            models.EventStatusApproved,
		"suspended_by":      nil,
		"suspended_at":      nil,
		"suspension_reason": nil,
		"reviewed_by":       reviewedBy,
		"reviewed_at":       reviewedAt,
	}
	if comments != nil {
		updates["review_comments"] = comments
	}

	if err := db.Model(&models.Event{}).
		Where("id = ?", id).
		Updates(updates).Error; err != nil {
		return nil, err
	}

	var confirmedOrderRows []lockedTicketRow
	if err := db.Raw(
		`SELECT id FROM orders WHERE event_id = ? AND status = 'CONFIRMED' ORDER BY id ASC FOR UPDATE`,
		id,
	).Scan(&confirmedOrderRows).Error; err != nil {
		return nil, err
	}

	var restoredTickets int64
	if len(confirmedOrderRows) > 0 {
		confirmedOrderIDs := make([]uuid.UUID, 0, len(confirmedOrderRows))
		for _, rOrd := range confirmedOrderRows {
			confirmedOrderIDs = append(confirmedOrderIDs, rOrd.ID)
		}

		var suspendedTicketRows []lockedTicketRow
		if err := db.Raw(
			`SELECT t.id
			 FROM tickets t
			 JOIN order_items oi ON oi.id = t.order_item_id
			 WHERE oi.order_id IN ? AND t.status = 'SUSPENDED'
			 ORDER BY t.id ASC
			 FOR UPDATE OF t`,
			confirmedOrderIDs,
		).Scan(&suspendedTicketRows).Error; err != nil {
			return nil, err
		}

		if len(suspendedTicketRows) > 0 {
			ticketIDs := make([]uuid.UUID, 0, len(suspendedTicketRows))
			for _, tr := range suspendedTicketRows {
				ticketIDs = append(ticketIDs, tr.ID)
			}
			res := db.Exec(
				`UPDATE tickets SET status = 'VALID' WHERE id IN ?`,
				ticketIDs,
			)
			if res.Error != nil {
				return nil, res.Error
			}
			restoredTickets = res.RowsAffected
		}
	}

	updatedEvent, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return &UnsuspensionCascadeResult{
		Event:           updatedEvent,
		RestoredTickets: restoredTickets,
	}, nil
}
