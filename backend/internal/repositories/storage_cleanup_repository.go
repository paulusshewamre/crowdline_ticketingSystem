package repositories

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"crowdline/backend/internal/database"
)

type GORMStorageKeyLookupRepository struct {
	db *gorm.DB
}

func NewStorageKeyLookupRepository(db *gorm.DB) *GORMStorageKeyLookupRepository {
	return &GORMStorageKeyLookupRepository{db: db}
}

func (r *GORMStorageKeyLookupRepository) FilterExistingKeys(ctx context.Context, keys []string) (map[string]struct{}, error) {
	existing := make(map[string]struct{})
	if len(keys) == 0 {
		return existing, nil
	}

	seen := make(map[string]struct{}, len(keys))
	unique := make([]string, 0, len(keys))
	for _, k := range keys {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		unique = append(unique, trimmed)
	}
	if len(unique) == 0 {
		return existing, nil
	}

	db := database.DBFromContext(ctx, r.db)
	if db == nil {
		return nil, fmt.Errorf("storage key lookup repository database is nil")
	}

	const chunkSize = 500
	for start := 0; start < len(unique); start += chunkSize {
		end := start + chunkSize
		if end > len(unique) {
			end = len(unique)
		}
		batch := unique[start:end]

		var found []string
		err := db.Raw(`
			SELECT storage_key FROM organizer_documents WHERE storage_key = ANY($1::text[])
			UNION
			SELECT storage_key FROM event_documents WHERE storage_key = ANY($1::text[])
			UNION
			SELECT storage_key FROM event_images WHERE storage_key = ANY($1::text[])
		`, batch).Scan(&found).Error
		if err != nil {
			return nil, fmt.Errorf("lookup referenced storage keys: %w", err)
		}

		for _, k := range found {
			existing[k] = struct{}{}
		}
	}

	return existing, nil
}
