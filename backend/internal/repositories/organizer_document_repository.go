package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

type gormOrganizerDocumentRepository struct {
	db *gorm.DB
}

// NewOrganizerDocumentRepository returns a PostgreSQL/GORM-backed OrganizerDocumentRepository.
func NewOrganizerDocumentRepository(db *gorm.DB) OrganizerDocumentRepository {
	return &gormOrganizerDocumentRepository{db: db}
}

func (r *gormOrganizerDocumentRepository) Create(ctx context.Context, doc *models.OrganizerDocument) error {
	db := database.DBFromContext(ctx, r.db)
	if err := db.Create(doc).Error; err != nil {
		return translatePGError(err, "STORAGE_KEY_CONFLICT", "Document storage key already exists")
	}
	return nil
}

func (r *gormOrganizerDocumentRepository) ListByOrganizerID(ctx context.Context, organizerID uuid.UUID) ([]models.OrganizerDocument, error) {
	db := database.DBFromContext(ctx, r.db)
	var docs []models.OrganizerDocument
	if err := db.Where("organizer_id = ?", organizerID).
		Order("uploaded_at DESC, id ASC").
		Find(&docs).Error; err != nil {
		return nil, err
	}
	return docs, nil
}

// GetByIDAndOrganizerID retrieves a document only if it belongs to the specified organizerID.
func (r *gormOrganizerDocumentRepository) GetByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) (*models.OrganizerDocument, error) {
	db := database.DBFromContext(ctx, r.db)
	var doc models.OrganizerDocument
	if err := db.Where("id = ? AND organizer_id = ?", id, organizerID).First(&doc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "DOCUMENT_NOT_FOUND", "Organizer document not found", nil)
		}
		return nil, err
	}
	return &doc, nil
}

// DeleteByIDAndOrganizerID deletes a document only if it belongs to the specified organizerID.
func (r *gormOrganizerDocumentRepository) DeleteByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) error {
	db := database.DBFromContext(ctx, r.db)
	res := db.Where("id = ? AND organizer_id = ?", id, organizerID).Delete(&models.OrganizerDocument{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.NewError(domain.ErrNotFound, "DOCUMENT_NOT_FOUND", "Organizer document not found", nil)
	}
	return nil
}
