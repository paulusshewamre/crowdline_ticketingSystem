package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"daftech/backend/internal/models"
)

// TransactionManager abstracts atomic unit-of-work execution across repositories.
// *database.TransactionManager satisfies this interface implicitly.
type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// UserListFilter defines validated pagination and filter criteria for admin user queries.
type UserListFilter struct {
	Role     *models.UserRole
	IsActive *bool
	Query    string
	Page     int
	Limit    int
}

// UserRepository defines persistence operations for the `users` table.
type UserRepository interface {
	Create(ctx context.Context, user *models.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.User, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.User, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, fullName string, phone *string) (*models.User, error)
	UpdatePasswordAndBumpTokenVersion(ctx context.Context, id uuid.UUID, passwordHash string) (*models.User, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, isActive bool, bumpTokenVersion bool) (*models.User, error)
	List(ctx context.Context, filter UserListFilter) ([]models.User, int64, error)
}

// RefreshTokenRepository defines persistence and row-locked rotation operations for `refresh_tokens`.
type RefreshTokenRepository interface {
	Create(ctx context.Context, token *models.RefreshToken) error
	GetByHash(ctx context.Context, tokenHash string) (*models.RefreshToken, error)
	GetByHashForUpdate(ctx context.Context, tokenHash string) (*models.RefreshToken, error)
	MarkRotated(ctx context.Context, id uuid.UUID, usedAt time.Time) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID, reason string, revokedAt time.Time) error
	RevokeAllByUserID(ctx context.Context, userID uuid.UUID, reason string, revokedAt time.Time) error
}

// AuditLogRepository defines append-only persistence for `audit_logs` (DEC-32).
type AuditLogRepository interface {
	Create(ctx context.Context, entry *models.AuditLog) error
}
