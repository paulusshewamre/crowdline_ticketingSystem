package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"daftech/backend/internal/database"
	"daftech/backend/internal/domain"
	"daftech/backend/internal/models"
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
