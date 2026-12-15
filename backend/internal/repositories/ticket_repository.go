package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type GORMTicketRepository struct {
	db *gorm.DB
}

func NewTicketRepository(db *gorm.DB) *GORMTicketRepository {
	return &GORMTicketRepository{db: db}
}

func (r *GORMTicketRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func (r *GORMTicketRepository) CreateBatch(ctx context.Context, tickets []models.Ticket) error {
	if len(tickets) == 0 {
		return nil
	}
	if err := r.conn(ctx).Create(&tickets).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GORMTicketRepository) ListByCustomerID(ctx context.Context, customerID uuid.UUID, filter TicketListFilter) ([]TicketSummaryRecord, int64, error) {
	page, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}
	_ = page

	base := r.conn(ctx).
		Table("tickets AS t").
		Joins("JOIN order_items AS oi ON oi.id = t.order_item_id").
		Joins("JOIN orders AS o ON o.id = oi.order_id").
		Joins("JOIN events AS e ON e.id = o.event_id").
		Joins("JOIN ticket_categories AS tc ON tc.id = oi.ticket_category_id").
		Where("o.customer_id = ?", customerID)

	if filter.EventID != nil {
		base = base.Where("o.event_id = ?", *filter.EventID)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	type flatRow struct {
		ID               uuid.UUID
		TicketNumber     string
		OrderItemID      uuid.UUID
		TicketSequence   int
		QRPayload        string
		Status           models.TicketStatus
		IssuedAt         time.Time
		CheckedInAt      *time.Time
		OrderID          uuid.UUID
		OrderNumber      string
		OrderStatus      models.OrderStatus
		EventID          uuid.UUID
		EventName        string
		EventStartDate   time.Time
		EventEndDate     *time.Time
		EventLocation    string
		TicketCategoryID uuid.UUID
		TicketCategory   string
		UnitPrice        string
		Currency         string
	}

	var rows []flatRow
	err = base.
		Select(`
			t.id, t.ticket_number, t.order_item_id, t.ticket_sequence, t.qr_payload,
			t.status, t.issued_at, t.checked_in_at,
			o.id AS order_id, o.order_number, o.status AS order_status,
			e.id AS event_id, e.name AS event_name, e.start_date AS event_start_date,
			e.end_date AS event_end_date, e.location AS event_location,
			tc.id AS ticket_category_id, tc.name AS ticket_category,
			oi.unit_price, o.currency
		`).
		Order("t.issued_at DESC, t.id DESC").
		Offset(offset).
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]TicketSummaryRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, TicketSummaryRecord{
			Ticket: models.Ticket{
				ID:             row.ID,
				TicketNumber:   row.TicketNumber,
				OrderItemID:    row.OrderItemID,
				TicketSequence: row.TicketSequence,
				QRPayload:      row.QRPayload,
				Status:         row.Status,
				IssuedAt:       row.IssuedAt,
				CheckedInAt:    row.CheckedInAt,
			},
			OrderID:          row.OrderID,
			OrderNumber:      row.OrderNumber,
			OrderStatus:      row.OrderStatus,
			EventID:          row.EventID,
			EventName:        row.EventName,
			EventStartDate:   row.EventStartDate,
			EventEndDate:     row.EventEndDate,
			EventLocation:    row.EventLocation,
			TicketCategoryID: row.TicketCategoryID,
			TicketCategory:   row.TicketCategory,
			UnitPrice:        row.UnitPrice,
			Currency:         row.Currency,
		})
	}

	return out, total, nil
}

func (r *GORMTicketRepository) GetDetailByIDAndCustomerID(ctx context.Context, ticketID, customerID uuid.UUID) (*TicketSummaryRecord, error) {
	return r.getSummaryWhere(ctx, "t.id = ? AND o.customer_id = ?", ticketID, customerID)
}

func (r *GORMTicketRepository) GetSummaryByID(ctx context.Context, ticketID uuid.UUID) (*TicketSummaryRecord, error) {
	return r.getSummaryWhere(ctx, "t.id = ?", ticketID)
}

func (r *GORMTicketRepository) getSummaryWhere(ctx context.Context, whereSQL string, args ...any) (*TicketSummaryRecord, error) {
	type flatRow struct {
		ID               uuid.UUID
		TicketNumber     string
		OrderItemID      uuid.UUID
		TicketSequence   int
		QRPayload        string
		Status           models.TicketStatus
		IssuedAt         time.Time
		CheckedInAt      *time.Time
		OrderID          uuid.UUID
		OrderNumber      string
		OrderStatus      models.OrderStatus
		EventID          uuid.UUID
		EventName        string
		EventStartDate   time.Time
		EventEndDate     *time.Time
		EventLocation    string
		TicketCategoryID uuid.UUID
		TicketCategory   string
		UnitPrice        string
		Currency         string
	}

	var row flatRow
	err := r.conn(ctx).
		Table("tickets AS t").
		Select(`
			t.id, t.ticket_number, t.order_item_id, t.ticket_sequence, t.qr_payload,
			t.status, t.issued_at, t.checked_in_at,
			o.id AS order_id, o.order_number, o.status AS order_status,
			e.id AS event_id, e.name AS event_name, e.start_date AS event_start_date,
			e.end_date AS event_end_date, e.location AS event_location,
			tc.id AS ticket_category_id, tc.name AS ticket_category,
			oi.unit_price, o.currency
		`).
		Joins("JOIN order_items AS oi ON oi.id = t.order_item_id").
		Joins("JOIN orders AS o ON o.id = oi.order_id").
		Joins("JOIN events AS e ON e.id = o.event_id").
		Joins("JOIN ticket_categories AS tc ON tc.id = oi.ticket_category_id").
		Where(whereSQL, args...).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	return &TicketSummaryRecord{
		Ticket: models.Ticket{
			ID:             row.ID,
			TicketNumber:   row.TicketNumber,
			OrderItemID:    row.OrderItemID,
			TicketSequence: row.TicketSequence,
			QRPayload:      row.QRPayload,
			Status:         row.Status,
			IssuedAt:       row.IssuedAt,
			CheckedInAt:    row.CheckedInAt,
		},
		OrderID:          row.OrderID,
		OrderNumber:      row.OrderNumber,
		OrderStatus:      row.OrderStatus,
		EventID:          row.EventID,
		EventName:        row.EventName,
		EventStartDate:   row.EventStartDate,
		EventEndDate:     row.EventEndDate,
		EventLocation:    row.EventLocation,
		TicketCategoryID: row.TicketCategoryID,
		TicketCategory:   row.TicketCategory,
		UnitPrice:        row.UnitPrice,
		Currency:         row.Currency,
	}, nil
}

func (r *GORMTicketRepository) GetByQRTokenHashForUpdate(ctx context.Context, tokenHash string) (*models.Ticket, uuid.UUID, error) {
	type lockedRow struct {
		models.Ticket
		EventID uuid.UUID
	}
	var row lockedRow
	err := r.conn(ctx).
		Table("tickets AS t").
		Select("t.*, o.event_id").
		Joins("JOIN order_items AS oi ON oi.id = t.order_item_id").
		Joins("JOIN orders AS o ON o.id = oi.order_id").
		Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "t"}}).
		Where("t.qr_token_hash = ?", tokenHash).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, uuid.Nil, domain.ErrNotFound
		}
		return nil, uuid.Nil, err
	}
	t := row.Ticket
	return &t, row.EventID, nil
}

func (r *GORMTicketRepository) GetByTicketNumberForUpdate(ctx context.Context, ticketNumber string) (*models.Ticket, uuid.UUID, error) {
	type lockedRow struct {
		models.Ticket
		EventID uuid.UUID
	}
	var row lockedRow
	err := r.conn(ctx).
		Table("tickets AS t").
		Select("t.*, o.event_id").
		Joins("JOIN order_items AS oi ON oi.id = t.order_item_id").
		Joins("JOIN orders AS o ON o.id = oi.order_id").
		Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "t"}}).
		Where("t.ticket_number = ?", ticketNumber).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, uuid.Nil, domain.ErrNotFound
		}
		return nil, uuid.Nil, err
	}
	t := row.Ticket
	return &t, row.EventID, nil
}

func (r *GORMTicketRepository) MarkUsedIfValid(ctx context.Context, ticketID uuid.UUID, checkedInAt time.Time) (bool, error) {
	res := r.conn(ctx).
		Model(&models.Ticket{}).
		Where("id = ? AND status = ?", ticketID, models.TicketStatusValid).
		Updates(map[string]any{
			"status":        models.TicketStatusUsed,
			"checked_in_at": checkedInAt.UTC(),
		})
	if res.Error != nil {
		return false, translateEventPGError(res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *GORMTicketRepository) LockByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) ([]models.Ticket, error) {
	var tickets []models.Ticket
	err := r.conn(ctx).
		Table("tickets AS t").
		Select("t.*").
		Joins("JOIN order_items AS oi ON oi.id = t.order_item_id").
		Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "t"}}).
		Where("oi.order_id = ?", orderID).
		Order("t.id ASC").
		Find(&tickets).Error
	if err != nil {
		return nil, err
	}
	return tickets, nil
}

func (r *GORMTicketRepository) CancelByOrderID(ctx context.Context, orderID uuid.UUID) (int64, error) {
	res := r.conn(ctx).Exec(`
		UPDATE tickets AS t
		SET status = ?
		FROM order_items AS oi
		WHERE oi.id = t.order_item_id
		  AND oi.order_id = ?
		  AND t.status IN (?, ?)
	`, models.TicketStatusCancelled, orderID, models.TicketStatusValid, models.TicketStatusSuspended)
	if res.Error != nil {
		return 0, translateEventPGError(res.Error)
	}
	return res.RowsAffected, nil
}
