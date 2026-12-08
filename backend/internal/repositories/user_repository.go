package repositories

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"daftech/backend/internal/database"
	"daftech/backend/internal/domain"
	"daftech/backend/internal/models"
)

type pgUserRepository struct {
	db *gorm.DB
}

// NewUserRepository constructs a PostgreSQL-backed UserRepository.
func NewUserRepository(db *gorm.DB) UserRepository {
	return &pgUserRepository{db: db}
}

func (r *pgUserRepository) Create(ctx context.Context, user *models.User) error {
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	db := database.DBFromContext(ctx, r.db)

	if err := db.Create(user).Error; err != nil {
		return translatePGError(err, "EMAIL_ALREADY_EXISTS", "A user with this email already exists")
	}
	return nil
}

func (r *pgUserRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	db := database.DBFromContext(ctx, r.db)

	var user models.User
	if err := db.Where("id = ?", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *pgUserRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error) {
	db := database.DBFromContext(ctx, r.db)

	var user models.User
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *pgUserRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	db := database.DBFromContext(ctx, r.db)

	var user models.User
	if err := db.Where("LOWER(email) = ?", normalized).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *pgUserRepository) UpdateProfile(ctx context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error) {
	db := database.DBFromContext(ctx, r.db)

	res := db.Model(&models.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"full_name": fullName,
			"phone":     phone,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}

	return r.GetByID(ctx, id)
}

func (r *pgUserRepository) UpdatePasswordAndBumpTokenVersion(ctx context.Context, id uuid.UUID, passwordHash string) (*models.User, error) {
	db := database.DBFromContext(ctx, r.db)

	res := db.Model(&models.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password_hash": passwordHash,
			"token_version": gorm.Expr("token_version + 1"),
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}

	return r.GetByID(ctx, id)
}

func (r *pgUserRepository) UpdateStatus(ctx context.Context, id uuid.UUID, isActive bool, bumpTokenVersion bool) (*models.User, error) {
	db := database.DBFromContext(ctx, r.db)

	updates := map[string]any{
		"is_active": isActive,
	}
	if bumpTokenVersion {
		updates["token_version"] = gorm.Expr("token_version + 1")
	}

	res := db.Model(&models.User{}).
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

func (r *pgUserRepository) List(ctx context.Context, filter UserListFilter) ([]models.User, int64, error) {
	db := database.DBFromContext(ctx, r.db)
	query := db.Model(&models.User{})

	if filter.Role != nil && *filter.Role != "" {
		query = query.Where("role = ?", *filter.Role)
	}
	if filter.IsActive != nil {
		query = query.Where("is_active = ?", *filter.IsActive)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		query = query.Where(`(full_name ILIKE ? ESCAPE '\' OR email ILIKE ? ESCAPE '\')`, pattern, pattern)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	var users []models.User
	if err := query.
		Order("created_at DESC, id ASC").
		Limit(limit).
		Offset(offset).
		Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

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
