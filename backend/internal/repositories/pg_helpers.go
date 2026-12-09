package repositories

import (
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"daftech/backend/internal/domain"
)

func translatePGError(err error, conflictCode, conflictMsg string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.NewError(domain.ErrConflict, conflictCode, conflictMsg, nil)
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.NewError(domain.ErrConflict, conflictCode, conflictMsg, nil)
	}
	return err
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(s)
}

// normalizePagination clamps defaults and guards (page - 1) * limit against integer overflow.
func normalizePagination(rawPage, rawLimit int) (page int, limit int, offset int, err error) {
	page = rawPage
	if page < 1 {
		page = 1
	}

	limit = rawLimit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	if page-1 > math.MaxInt/limit {
		return 0, 0, 0, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page number exceeds maximum supported pagination offset",
			nil,
		)
	}

	return page, limit, (page - 1) * limit, nil
}
