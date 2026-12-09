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

// OrganizerListFilter defines validated pagination and filter criteria for admin organizer queries.
type OrganizerListFilter struct {
	Status *models.ApprovalStatus
	Query  string
	Page   int
	Limit  int
}

// OrganizerListRecord pairs an organizer profile with its document count and owner summary.
type OrganizerListRecord struct {
	Profile       models.OrganizerProfile
	DocumentCount int64
	OwnerID       uuid.UUID
	OwnerFullName string
	OwnerEmail    string
}

// OrganizerRepository defines persistence operations for the `organizer_profiles` table.
type OrganizerRepository interface {
	CreateProfile(ctx context.Context, profile *models.OrganizerProfile) error
	GetByUserID(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error)
	GetByUserIDForUpdate(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.OrganizerProfile, error)
	GetAdminDetailByID(ctx context.Context, id uuid.UUID) (*OrganizerListRecord, error)
	UpdateProfile(ctx context.Context, profile *models.OrganizerProfile) (*models.OrganizerProfile, error)
	UpdateApprovalStatus(
		ctx context.Context,
		id uuid.UUID,
		status models.ApprovalStatus,
		rejectionReason *string,
		reviewedBy uuid.UUID,
		reviewedAt time.Time,
	) (*models.OrganizerProfile, error)
	List(ctx context.Context, filter OrganizerListFilter) ([]OrganizerListRecord, int64, error)
}

// OrganizerDocumentRepository defines ownership-scoped persistence operations for `organizer_documents`.
type OrganizerDocumentRepository interface {
	Create(ctx context.Context, doc *models.OrganizerDocument) error
	ListByOrganizerID(ctx context.Context, organizerID uuid.UUID) ([]models.OrganizerDocument, error)
	GetByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) (*models.OrganizerDocument, error)
	DeleteByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) error
}

// NotificationListFilter defines validated pagination and read-state filters for user notifications.
type NotificationListFilter struct {
	IsRead *bool
	Page   int
	Limit  int
}

// NotificationRepository defines ownership-scoped persistence operations for the `notifications` table.
type NotificationRepository interface {
	Create(ctx context.Context, notification *models.Notification) error
	ListByUserID(ctx context.Context, userID uuid.UUID, filter NotificationListFilter) ([]models.Notification, int64, error)
	CountUnreadByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	GetByIDAndUserID(ctx context.Context, id, userID uuid.UUID) (*models.Notification, error)
	MarkReadByID(ctx context.Context, id, userID uuid.UUID) (*models.Notification, error)
}
