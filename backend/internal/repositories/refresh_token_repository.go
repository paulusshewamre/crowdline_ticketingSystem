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

type pgRefreshTokenRepository struct {
	db *gorm.DB
}

// NewRefreshTokenRepository constructs a PostgreSQL-backed RefreshTokenRepository.
func NewRefreshTokenRepository(db *gorm.DB) RefreshTokenRepository {
	return &pgRefreshTokenRepository{db: db}
}

func (r *pgRefreshTokenRepository) Create(ctx context.Context, token *models.RefreshToken) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(token).Error; err != nil {
		return translatePGError(err, "REFRESH_TOKEN_CONFLICT", "Refresh token conflict")
	}
	return nil
}

func (r *pgRefreshTokenRepository) GetByHash(ctx context.Context, tokenHash string) (*models.RefreshToken, error) {
	db := database.DBFromContext(ctx, r.db)

	var token models.RefreshToken
	if err := db.Where("token_hash = ?", tokenHash).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	return &token, nil
}

func (r *pgRefreshTokenRepository) GetByHashForUpdate(ctx context.Context, tokenHash string) (*models.RefreshToken, error) {
	db := database.DBFromContext(ctx, r.db)

	var token models.RefreshToken
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("token_hash = ?", tokenHash).
		First(&token).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	return &token, nil
}

func (r *pgRefreshTokenRepository) MarkRotated(ctx context.Context, id uuid.UUID, usedAt time.Time) error {
	db := database.DBFromContext(ctx, r.db)

	res := db.Model(&models.RefreshToken{}).
		Where("id = ? AND used_at IS NULL AND revoked_at IS NULL", id).
		Updates(map[string]any{
			"used_at":       usedAt,
			"revoked_at":    usedAt,
			"revoke_reason": models.RevokeReasonRotated,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *pgRefreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID, reason string, revokedAt time.Time) error {
	db := database.DBFromContext(ctx, r.db)

	return db.Model(&models.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Updates(map[string]any{
			"revoked_at":    revokedAt,
			"revoke_reason": reason,
		}).Error
}

func (r *pgRefreshTokenRepository) RevokeAllByUserID(ctx context.Context, userID uuid.UUID, reason string, revokedAt time.Time) error {
	db := database.DBFromContext(ctx, r.db)

	return db.Model(&models.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Updates(map[string]any{
			"revoked_at":    revokedAt,
			"revoke_reason": reason,
		}).Error
}
