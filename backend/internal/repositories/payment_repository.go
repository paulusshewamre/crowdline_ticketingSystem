package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type GORMPaymentRepository struct {
	db *gorm.DB
}

func NewPaymentRepository(db *gorm.DB) *GORMPaymentRepository {
	return &GORMPaymentRepository{db: db}
}

func (r *GORMPaymentRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContext(ctx, r.db)
}

func (r *GORMPaymentRepository) Create(ctx context.Context, payment *models.Payment) error {
	if err := r.conn(ctx).Create(payment).Error; err != nil {
		return translateEventPGError(err)
	}
	return nil
}

func (r *GORMPaymentRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).Where("id = ?", id).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) GetByPaymentReference(ctx context.Context, paymentRef string) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).Where("payment_reference = ?", paymentRef).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) GetByPaymentReferenceForUpdate(ctx context.Context, paymentRef string) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("payment_reference = ?", paymentRef).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) LockByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) ([]models.Payment, error) {
	var payments []models.Payment
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ?", orderID).
		Order("id ASC").
		Find(&payments).Error
	if err != nil {
		return nil, err
	}
	return payments, nil
}

func (r *GORMPaymentRepository) GetInFlightByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ? AND status IN ?", orderID, []models.PaymentStatus{
			models.PaymentStatusInitiating,
			models.PaymentStatusPending,
			models.PaymentStatusInitiationUnknown,
		}).
		Order("created_at DESC, id ASC").
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) GetByOrderIDAndIdempotencyKey(ctx context.Context, orderID uuid.UUID, idempotencyKey string) (*models.Payment, error) {
	var p models.Payment
	err := r.conn(ctx).
		Where("order_id = ? AND idempotency_key = ?", orderID, idempotencyKey).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *GORMPaymentRepository) ListByOrderID(ctx context.Context, orderID uuid.UUID) ([]models.Payment, error) {
	var payments []models.Payment
	err := r.conn(ctx).
		Where("order_id = ?", orderID).
		Order("created_at DESC, id DESC").
		Find(&payments).Error
	if err != nil {
		return nil, err
	}
	return payments, nil
}

func marshalRawPayload(payload any) (*json.RawMessage, error) {
	if payload == nil {
		return nil, nil
	}
	switch v := payload.(type) {
	case *json.RawMessage:
		if v == nil {
			return nil, nil
		}
		cp := append(json.RawMessage(nil), *v...)
		return &cp, nil
	case json.RawMessage:
		cp := append(json.RawMessage(nil), v...)
		return &cp, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		raw := json.RawMessage(b)
		return &raw, nil
	}
}

func (r *GORMPaymentRepository) UpdateInitiationResult(
	ctx context.Context,
	id uuid.UUID,
	status models.PaymentStatus,
	providerRef *string,
	rawPayload any,
) (*models.Payment, error) {
	payloadJSON, err := marshalRawPayload(rawPayload)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{
		"status":     status,
		"updated_at": time.Now().UTC(),
	}
	if providerRef != nil {
		updates["provider_reference"] = *providerRef
	}
	if payloadJSON != nil {
		updates["raw_provider_payload"] = *payloadJSON
	}

	res := r.conn(ctx).Model(&models.Payment{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return nil, translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetByIDForUpdate(ctx, id)
}

func (r *GORMPaymentRepository) UpdateVerificationResult(
	ctx context.Context,
	id uuid.UUID,
	status models.PaymentStatus,
	providerRef *string,
	failureReason *string,
	rawPayload any,
	verifiedAt time.Time,
) (*models.Payment, error) {
	payloadJSON, err := marshalRawPayload(rawPayload)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{
		"status":         status,
		"failure_reason": failureReason,
		"verified_at":    verifiedAt.UTC(),
		"updated_at":     time.Now().UTC(),
	}
	if providerRef != nil && *providerRef != "" {
		updates["provider_reference"] = *providerRef
	}
	if payloadJSON != nil {
		updates["raw_provider_payload"] = *payloadJSON
	}

	res := r.conn(ctx).Model(&models.Payment{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return nil, translateEventPGError(res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetByIDForUpdate(ctx, id)
}

func (r *GORMPaymentRepository) ListAdminPayments(ctx context.Context, filter AdminPaymentListFilter) ([]AdminPaymentRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	base := r.conn(ctx).
		Table("payments AS p").
		Joins("JOIN orders AS o ON o.id = p.order_id").
		Joins("JOIN events AS ev ON ev.id = o.event_id")

	if filter.Status != nil {
		base = base.Where("p.status = ?", *filter.Status)
	}
	if filter.OrderID != nil {
		base = base.Where("p.order_id = ?", *filter.OrderID)
	}
	if filter.From != nil {
		base = base.Where("p.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		base = base.Where("p.created_at <= ?", *filter.To)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + escapeLike(q) + "%"
		base = base.Where(
			`(p.payment_reference ILIKE ? ESCAPE '\' OR COALESCE(p.provider_reference, '') ILIKE ? ESCAPE '\' OR o.order_number ILIKE ? ESCAPE '\' OR ev.name ILIKE ? ESCAPE '\')`,
			like, like, like, like,
		)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	type row struct {
		ID                uuid.UUID            `gorm:"column:id"`
		OrderID           uuid.UUID            `gorm:"column:order_id"`
		Provider          string               `gorm:"column:provider"`
		PaymentReference  string               `gorm:"column:payment_reference"`
		ProviderReference *string              `gorm:"column:provider_reference"`
		IdempotencyKey    string               `gorm:"column:idempotency_key"`
		Amount            string               `gorm:"column:amount"`
		Currency          string               `gorm:"column:currency"`
		Status            models.PaymentStatus `gorm:"column:status"`
		FailureReason     *string              `gorm:"column:failure_reason"`
		VerifiedAt        *time.Time           `gorm:"column:verified_at"`
		CreatedAt         time.Time            `gorm:"column:created_at"`
		UpdatedAt         time.Time            `gorm:"column:updated_at"`
		OrderNumber       string               `gorm:"column:order_number"`
		OrderStatus       models.OrderStatus   `gorm:"column:order_status"`
		EventID           uuid.UUID            `gorm:"column:event_id"`
		EventName         string               `gorm:"column:event_name"`
	}

	var rows []row
	err = base.
		Select(`
			p.id, p.order_id, p.provider, p.payment_reference, p.provider_reference,
			p.idempotency_key, p.amount, p.currency, p.status, p.failure_reason,
			p.verified_at, p.created_at, p.updated_at,
			o.order_number, o.status AS order_status, ev.id AS event_id, ev.name AS event_name
		`).
		Order("p.created_at DESC, p.id DESC").
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]AdminPaymentRecord, 0, len(rows))
	for _, item := range rows {
		out = append(out, AdminPaymentRecord{
			Payment: models.Payment{
				ID:                item.ID,
				OrderID:           item.OrderID,
				Provider:          item.Provider,
				PaymentReference:  item.PaymentReference,
				ProviderReference: item.ProviderReference,
				IdempotencyKey:    item.IdempotencyKey,
				Amount:            item.Amount,
				Currency:          item.Currency,
				Status:            item.Status,
				FailureReason:     item.FailureReason,
				VerifiedAt:        item.VerifiedAt,
				CreatedAt:         item.CreatedAt,
				UpdatedAt:         item.UpdatedAt,
			},
			OrderNumber: item.OrderNumber,
			OrderStatus: item.OrderStatus,
			EventID:     item.EventID,
			EventName:   item.EventName,
		})
	}
	return out, total, nil
}
