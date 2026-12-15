package repositories

import (
	"context"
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

type gormOrganizerRepository struct {
	db *gorm.DB
}

// NewOrganizerRepository returns a PostgreSQL/GORM-backed OrganizerRepository.
func NewOrganizerRepository(db *gorm.DB) OrganizerRepository {
	return &gormOrganizerRepository{db: db}
}

func (r *gormOrganizerRepository) CreateProfile(ctx context.Context, profile *models.OrganizerProfile) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(profile).Error; err != nil {
		return translatePGError(err, "ORGANIZER_PROFILE_EXISTS", "An organizer profile already exists for this user")
	}
	return nil
}

func (r *gormOrganizerRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	db := database.DBFromContext(ctx, r.db)
	var profile models.OrganizerProfile
	if err := db.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_PROFILE_NOT_FOUND", "Organizer profile not found", nil)
		}
		return nil, err
	}
	return &profile, nil
}

func (r *gormOrganizerRepository) GetByUserIDForUpdate(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	db := database.DBFromContext(ctx, r.db)
	var profile models.OrganizerProfile
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ?", userID).
		First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_PROFILE_NOT_FOUND", "Organizer profile not found", nil)
		}
		return nil, err
	}
	return &profile, nil
}

func (r *gormOrganizerRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	db := database.DBFromContext(ctx, r.db)
	var profile models.OrganizerProfile
	if err := db.Where("id = ?", id).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
		}
		return nil, err
	}
	return &profile, nil
}

func (r *gormOrganizerRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	db := database.DBFromContext(ctx, r.db)
	var profile models.OrganizerProfile
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
		}
		return nil, err
	}
	return &profile, nil
}

type organizerAdminRow struct {
	models.OrganizerProfile
	DocumentCount int64     `gorm:"column:document_count"`
	OwnerID       uuid.UUID `gorm:"column:owner_id"`
	OwnerFullName string    `gorm:"column:owner_full_name"`
	OwnerEmail    string    `gorm:"column:owner_email"`
}

func (r *gormOrganizerRepository) GetAdminDetailByID(ctx context.Context, id uuid.UUID) (*OrganizerListRecord, error) {
	db := database.DBFromContext(ctx, r.db)

	var row organizerAdminRow
	err := db.Table("organizer_profiles").
		Select(`
			organizer_profiles.*,
			COALESCE(doc_counts.document_count, 0) AS document_count,
			users.id AS owner_id,
			users.full_name AS owner_full_name,
			users.email AS owner_email
		`).
		Joins("JOIN users ON users.id = organizer_profiles.user_id").
		Joins(`LEFT JOIN (
			SELECT organizer_id, COUNT(*) AS document_count
			FROM organizer_documents
			GROUP BY organizer_id
		) doc_counts ON doc_counts.organizer_id = organizer_profiles.id`).
		Where("organizer_profiles.id = ?", id).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_NOT_FOUND", "Organizer profile not found", nil)
		}
		return nil, err
	}

	return &OrganizerListRecord{
		Profile:       row.OrganizerProfile,
		DocumentCount: row.DocumentCount,
		OwnerID:       row.OwnerID,
		OwnerFullName: row.OwnerFullName,
		OwnerEmail:    row.OwnerEmail,
	}, nil
}

func (r *gormOrganizerRepository) UpdateProfile(ctx context.Context, profile *models.OrganizerProfile) (*models.OrganizerProfile, error) {
	db := database.DBFromContext(ctx, r.db)

	updates := map[string]any{
		"organization_name":   profile.OrganizationName,
		"organization_type":   profile.OrganizationType,
		"registration_number": profile.RegistrationNumber,
		"contact_email":       profile.ContactEmail,
		"contact_phone":       profile.ContactPhone,
		"address":             profile.Address,
		"approval_status":     profile.ApprovalStatus,
		"rejection_reason":    profile.RejectionReason,
		"reviewed_by":         profile.ReviewedBy,
		"reviewed_at":         profile.ReviewedAt,
		"updated_at":          gorm.Expr("NOW()"),
	}

	res := db.Model(&models.OrganizerProfile{}).
		Where("id = ?", profile.ID).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.NewError(domain.ErrNotFound, "ORGANIZER_PROFILE_NOT_FOUND", "Organizer profile not found", nil)
	}

	return r.GetByID(ctx, profile.ID)
}

// UpdateApprovalStatus transitions an organizer profile from PENDING to APPROVED or REJECTED.
// Must be invoked inside a transaction after GetByIDForUpdate so audit logs and notifications commit atomically.
func (r *gormOrganizerRepository) UpdateApprovalStatus(
	ctx context.Context,
	id uuid.UUID,
	status models.ApprovalStatus,
	rejectionReason *string,
	reviewedBy uuid.UUID,
	reviewedAt time.Time,
) (*models.OrganizerProfile, error) {
	if status != models.ApprovalStatusApproved && status != models.ApprovalStatusRejected {
		return nil, domain.NewError(domain.ErrInvalidStateTransition, "INVALID_STATE_TRANSITION", "Approval status can only transition to APPROVED or REJECTED", nil)
	}

	db := database.DBFromContext(ctx, r.db)

	updates := map[string]any{
		"approval_status":  status,
		"rejection_reason": rejectionReason,
		"reviewed_by":      reviewedBy,
		"reviewed_at":      reviewedAt.UTC(),
		"updated_at":       gorm.Expr("NOW()"),
	}

	res := db.Model(&models.OrganizerProfile{}).
		Where("id = ? AND approval_status = ?", id, models.ApprovalStatusPending).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		existing, getErr := r.GetByID(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		return nil, domain.NewError(
			domain.ErrInvalidStateTransition,
			"INVALID_STATE_TRANSITION",
			"Organizer application is not in PENDING status",
			map[string]any{"current_status": existing.ApprovalStatus},
		)
	}

	return r.GetByID(ctx, id)
}

func (r *gormOrganizerRepository) List(ctx context.Context, filter OrganizerListFilter) ([]OrganizerListRecord, int64, error) {
	_, limit, offset, err := normalizePagination(filter.Page, filter.Limit)
	if err != nil {
		return nil, 0, err
	}

	db := database.DBFromContext(ctx, r.db)

	baseQuery := db.Table("organizer_profiles").
		Joins("JOIN users ON users.id = organizer_profiles.user_id")

	if filter.Status != nil {
		baseQuery = baseQuery.Where("organizer_profiles.approval_status = ?", *filter.Status)
	}

	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		baseQuery = baseQuery.Where(
			`(organizer_profiles.organization_name ILIKE ? ESCAPE '\'
			  OR organizer_profiles.contact_email ILIKE ? ESCAPE '\'
			  OR COALESCE(organizer_profiles.registration_number, '') ILIKE ? ESCAPE '\'
			  OR users.full_name ILIKE ? ESCAPE '\'
			  OR users.email ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern, pattern,
		)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []organizerAdminRow
	err = baseQuery.
		Select(`
			organizer_profiles.*,
			COALESCE(doc_counts.document_count, 0) AS document_count,
			users.id AS owner_id,
			users.full_name AS owner_full_name,
			users.email AS owner_email
		`).
		Joins(`LEFT JOIN (
			SELECT organizer_id, COUNT(*) AS document_count
			FROM organizer_documents
			GROUP BY organizer_id
		) doc_counts ON doc_counts.organizer_id = organizer_profiles.id`).
		Order("CASE WHEN organizer_profiles.approval_status = 'PENDING' THEN 0 ELSE 1 END ASC, organizer_profiles.created_at DESC, organizer_profiles.id ASC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	records := make([]OrganizerListRecord, 0, len(rows))
	for i := range rows {
		records = append(records, OrganizerListRecord{
			Profile:       rows[i].OrganizerProfile,
			DocumentCount: rows[i].DocumentCount,
			OwnerID:       rows[i].OwnerID,
			OwnerFullName: rows[i].OwnerFullName,
			OwnerEmail:    rows[i].OwnerEmail,
		})
	}

	return records, total, nil
}
