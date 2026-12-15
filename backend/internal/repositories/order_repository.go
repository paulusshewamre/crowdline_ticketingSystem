package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type GORMOrderRepository struct {
	db *gorm.DB
}

func NewOrderRepository(db *gorm.DB) *GORMOrderRepository {
	return &GORMOrderRepository{db: db}
}

func (r *GORMOrderRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func (r *GORMOrderRepository) CreateWithItems(ctx context.Context, order *models.Order, items []models.OrderItem) error {
	tx := r.conn(ctx)
	if err := tx.Create(order).Error; err != nil {
		return translateEventPGError(err)
	}
	if len(items) > 0 {
		for i := range items {
			items[i].OrderID = order.ID
		}
		if err := tx.Create(&items).Error; err != nil {
			return translateEventPGError(err)
		}
		order.Items = items
	}
	return nil
}

func (r *GORMOrderRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	var order models.Order
	err := r.conn(ctx).Where("id = ?", id).First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

func (r *GORMOrderRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	var order models.Order
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

func (r *GORMOrderRepository) GetByReservationIDForUpdate(ctx context.Context, reservationID uuid.UUID) (*models.Order, error) {
	var order models.Order
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("reservation_id = ?", reservationID).
		First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &order, nil
}

func (r *GORMOrderRepository) GetDetailByID(ctx context.Context, id uuid.UUID) (*OrderDetailRecord, error) {
	conn := r.conn(ctx)
	var order models.Order
	if err := conn.Where("id = ?", id).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	var items []models.OrderItem
	if err := conn.Preload("TicketCategory").Where("order_id = ?", order.ID).Order("ticket_category_id ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}

	var payments []models.Payment
	if err := conn.Where("order_id = ?", order.ID).Order("created_at DESC, id DESC").Find(&payments).Error; err != nil {
		return nil, err
	}

	var commRecord models.CommissionRecord
	var commPtr *models.CommissionRecord
	err := conn.Where("order_id = ?", order.ID).First(&commRecord).Error
	if err == nil {
		cp := commRecord
		commPtr = &cp
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return &OrderDetailRecord{
		Order:            order,
		Items:            items,
		Payments:         payments,
		CommissionRecord: commPtr,
	}, nil
}

func (r *GORMOrderRepository) ListByCustomerID(ctx context.Context, customerID uuid.UUID, filter OrderListFilter) ([]models.Order, int64, error) {
	page, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}
	_ = page

	q := r.conn(ctx).Model(&models.Order{}).Where("customer_id = ?", customerID)
	if filter.Status != nil {
		q = q.Where("status = ?", *filter.Status)
	}
	if filter.EventID != nil {
		q = q.Where("event_id = ?", *filter.EventID)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []models.Order
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (r *GORMOrderRepository) ListAdmin(ctx context.Context, filter OrderListFilter) ([]models.Order, int64, error) {
	page, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}
	_ = page

	q := r.conn(ctx).Model(&models.Order{})
	if filter.Status != nil {
		q = q.Where("status = ?", *filter.Status)
	}
	if filter.EventID != nil {
		q = q.Where("event_id = ?", *filter.EventID)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []models.Order
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (r *GORMOrderRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status models.OrderStatus) error {
	res := r.conn(ctx).
		Model(&models.Order{}).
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

func (r *GORMOrderRepository) ConvertReservedToSold(ctx context.Context, categoryID uuid.UUID, quantity int) error {
	if quantity <= 0 {
		return fmt.Errorf("quantity must be positive")
	}
	res := r.conn(ctx).Exec(`
		UPDATE ticket_categories
		SET reserved_quantity = reserved_quantity - ?,
		    sold_quantity = sold_quantity + ?,
		    updated_at = NOW()
		WHERE id = ?
		  AND reserved_quantity >= ?
		  AND (sold_quantity + reserved_quantity) <= total_quantity
	`, quantity, quantity, categoryID, quantity)
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected != 1 {
		return domain.NewError(
			domain.ErrConflict,
			"INSUFFICIENT_RESERVED_INVENTORY",
			"Insufficient reserved ticket quantity to fulfill order",
			nil,
		)
	}
	return nil
}

func (r *GORMOrderRepository) IncrementSoldFromUnallocated(ctx context.Context, categoryID uuid.UUID, quantity int) error {
	if quantity <= 0 {
		return fmt.Errorf("quantity must be positive")
	}
	res := r.conn(ctx).Exec(`
		UPDATE ticket_categories
		SET sold_quantity = sold_quantity + ?,
		    updated_at = NOW()
		WHERE id = ?
		  AND (sold_quantity + reserved_quantity + ?) <= total_quantity
	`, quantity, categoryID, quantity)
	if res.Error != nil {
		return translateEventPGError(res.Error)
	}
	if res.RowsAffected != 1 {
		return domain.NewError(
			domain.ErrConflict,
			"EVENT_SOLD_OUT",
			"No unallocated ticket capacity remains for late payment fulfillment",
			nil,
		)
	}
	return nil
}
