package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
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

// AuditLogListFilter defines validated filters for chronological admin audit queries.
type AuditLogListFilter struct {
	EntityType string
	Action     string
	UserID     *uuid.UUID
	From       *time.Time
	To         *time.Time
	Page       int
	Limit      int
}

// AuditLogRecord bundles an append-only audit entry with optional joined actor metadata.
type AuditLogRecord struct {
	Entry      models.AuditLog
	ActorName  *string
	ActorEmail *string
	ActorRole  *string
}

// AuditLogQueryRepository defines read-only chronological querying over `audit_logs` (FR-18, DEC-32).
// It intentionally exposes zero Update or Delete operations.
type AuditLogQueryRepository interface {
	List(ctx context.Context, filter AuditLogListFilter) ([]AuditLogRecord, int64, error)
}

// StorageKeyLookupRepository checks which storage keys are still referenced by active document/image rows (§18.2).
type StorageKeyLookupRepository interface {
	FilterExistingKeys(ctx context.Context, keys []string) (map[string]struct{}, error)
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

// PublicEventListFilter defines validated discovery filters for public APPROVED events (FR-07).
type PublicEventListFilter struct {
	Query    string
	Category *models.EventCategory
	DateFrom *time.Time
	DateTo   *time.Time
	Location string
	Page     int
	Limit    int
}

// PublicEventRecord pairs an APPROVED event with organizer info, primary image, and active category rollup.
type PublicEventRecord struct {
	Event            models.Event
	OrganizerID      uuid.UUID
	OrganizerName    string
	StartingPrice    *string
	Currency         string
	AvailableTickets int
	PrimaryImageID   *uuid.UUID
}

// OrganizerEventListFilter defines validated filters for an organizer's own event list.
type OrganizerEventListFilter struct {
	Status *models.EventStatus
	Query  string
	Page   int
	Limit  int
}

// OrganizerEventListRecord pairs an organizer's event with live ticket allocation and sales/hold flags.
type OrganizerEventListRecord struct {
	Event             models.Event
	AllocatedQuantity int
	HasSalesOrHolds   bool
}

// AdminEventListFilter defines validated filters for the admin event moderation queue (FR-06).
type AdminEventListFilter struct {
	Status      *models.EventStatus
	OrganizerID *uuid.UUID
	Category    *models.EventCategory
	Query       string
	Page        int
	Limit       int
}

// AdminEventListRecord pairs an event with organizer details and ticket allocation summary.
type AdminEventListRecord struct {
	Event                   models.Event
	AllocatedQuantity       int
	HasSalesOrHolds         bool
	OrganizerUserID         uuid.UUID
	OrganizerName           string
	OrganizerApprovalStatus models.ApprovalStatus
	OrganizerContactEmail   string
}

// SuspensionCascadeResult summarizes atomic side effects when an APPROVED event is suspended (FR-06).
type SuspensionCascadeResult struct {
	Event                 *models.Event
	CancelledReservations int64
	CancelledOrders       int64
	SuspendedTickets      int64
	AffectedCustomerIDs   []uuid.UUID
}

// UnsuspensionCascadeResult summarizes atomic side effects when a SUSPENDED event is reinstated (FR-06).
type UnsuspensionCascadeResult struct {
	Event           *models.Event
	RestoredTickets int64
}

// EventRepository defines persistence and moderation cascade operations for `events`.
type EventRepository interface {
	Create(ctx context.Context, event *models.Event) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Event, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Event, error)
	GetByIDAndOrganizerID(ctx context.Context, id, organizerID uuid.UUID) (*models.Event, error)
	GetByIDAndOrganizerIDForUpdate(ctx context.Context, id, organizerID uuid.UUID) (*models.Event, error)
	Update(ctx context.Context, event *models.Event) (*models.Event, error)
	ListPublic(ctx context.Context, filter PublicEventListFilter) ([]PublicEventRecord, int64, error)
	GetPublicDetailByID(ctx context.Context, id uuid.UUID) (*PublicEventRecord, error)
	ListByOrganizerID(ctx context.Context, organizerID uuid.UUID, filter OrganizerEventListFilter) ([]OrganizerEventListRecord, int64, error)
	ListAdmin(ctx context.Context, filter AdminEventListFilter) ([]AdminEventListRecord, int64, error)
	GetAdminDetailByID(ctx context.Context, id uuid.UUID) (*AdminEventListRecord, error)
	UpdateReviewDecision(
		ctx context.Context,
		id uuid.UUID,
		status models.EventStatus,
		reviewComments *string,
		reviewedBy uuid.UUID,
		reviewedAt time.Time,
		publishedAt *time.Time,
	) (*models.Event, error)
	SuspendCascade(
		ctx context.Context,
		id uuid.UUID,
		suspendedBy uuid.UUID,
		suspendedAt time.Time,
		reason string,
	) (*SuspensionCascadeResult, error)
	UnsuspendCascade(
		ctx context.Context,
		id uuid.UUID,
		reviewedBy uuid.UUID,
		reviewedAt time.Time,
		comments *string,
	) (*UnsuspensionCascadeResult, error)
}

// EventDocumentRepository defines event-scoped persistence operations for `event_documents`.
type EventDocumentRepository interface {
	Create(ctx context.Context, doc *models.EventDocument) error
	ListByEventID(ctx context.Context, eventID uuid.UUID) ([]models.EventDocument, error)
	CountByEventID(ctx context.Context, eventID uuid.UUID) (int64, error)
	GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.EventDocument, error)
	DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error
}

// EventImageRepository defines event-scoped persistence operations for `event_images`.
type EventImageRepository interface {
	Create(ctx context.Context, img *models.EventImage) error
	ListByEventID(ctx context.Context, eventID uuid.UUID) ([]models.EventImage, error)
	CountByEventID(ctx context.Context, eventID uuid.UUID) (int64, error)
	GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.EventImage, error)
	SetPrimary(ctx context.Context, eventID, imageID uuid.UUID) error
	DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error
}

// TicketCategoryRepository defines event-scoped persistence operations for `ticket_categories`.
type TicketCategoryRepository interface {
	Create(ctx context.Context, category *models.TicketCategory) error
	ListByEventID(ctx context.Context, eventID uuid.UUID, includeInactive bool) ([]models.TicketCategory, error)
	CountActiveByEventID(ctx context.Context, eventID uuid.UUID) (int64, error)
	GetByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error)
	GetByIDAndEventIDForUpdate(ctx context.Context, id, eventID uuid.UUID) (*models.TicketCategory, error)
	Update(ctx context.Context, category *models.TicketCategory) (*models.TicketCategory, error)
	SumAllocatedByEventID(ctx context.Context, eventID uuid.UUID) (int64, error)
	HasHistoricalReferences(ctx context.Context, categoryID uuid.UUID) (bool, error)
	DeleteByIDAndEventID(ctx context.Context, id, eventID uuid.UUID) error
}

// ReservationRepository defines persistence and inventory-hold operations for `reservations` and `reservation_items`.
type ReservationRepository interface {
	CreateWithItems(ctx context.Context, reservation *models.Reservation, items []models.ReservationItem) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Reservation, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Reservation, error)
	GetDetailByID(ctx context.Context, id uuid.UUID) (*models.Reservation, error)
	ListItemsByReservationID(ctx context.Context, reservationID uuid.UUID) ([]models.ReservationItem, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.ReservationStatus) error
	LockCategoriesByIDsForUpdate(ctx context.Context, eventID uuid.UUID, categoryIDs []uuid.UUID) ([]models.TicketCategory, error)
	IncrementReservedQuantity(ctx context.Context, categoryID uuid.UUID, delta int) error
	DecrementReservedQuantity(ctx context.Context, categoryID uuid.UUID, delta int) error
	LockAndCheckBlockingOrderForReservation(ctx context.Context, reservationID uuid.UUID) (bool, error)
	ExpireOverdueBatch(ctx context.Context, now time.Time, batchSize int) (int64, error)
}

// OrderListFilter defines validated pagination and filter criteria for customer/admin order queries.
type OrderListFilter struct {
	Status  *models.OrderStatus
	EventID *uuid.UUID
	Page    int
	Limit   int
}

// OrderDetailRecord bundles an Order with its line items, payment history, and optional commission record.
type OrderDetailRecord struct {
	Order            models.Order
	Items            []models.OrderItem
	Payments         []models.Payment
	CommissionRecord *models.CommissionRecord
}

// OrderRepository defines persistence and stock-transition operations for `orders` and `order_items`.
type OrderRepository interface {
	CreateWithItems(ctx context.Context, order *models.Order, items []models.OrderItem) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Order, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Order, error)
	GetByReservationIDForUpdate(ctx context.Context, reservationID uuid.UUID) (*models.Order, error)
	GetDetailByID(ctx context.Context, id uuid.UUID) (*OrderDetailRecord, error)
	ListByCustomerID(ctx context.Context, customerID uuid.UUID, filter OrderListFilter) ([]models.Order, int64, error)
	ListAdmin(ctx context.Context, filter OrderListFilter) ([]models.Order, int64, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.OrderStatus) error
	ConvertReservedToSold(ctx context.Context, categoryID uuid.UUID, quantity int) error
	IncrementSoldFromUnallocated(ctx context.Context, categoryID uuid.UUID, quantity int) error
}

// PaymentRepository defines persistence and row-locked operations for `payments`.
type PaymentRepository interface {
	Create(ctx context.Context, payment *models.Payment) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	GetByPaymentReference(ctx context.Context, paymentRef string) (*models.Payment, error)
	GetByPaymentReferenceForUpdate(ctx context.Context, paymentRef string) (*models.Payment, error)
	LockByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) ([]models.Payment, error)
	GetInFlightByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) (*models.Payment, error)
	GetByOrderIDAndIdempotencyKey(ctx context.Context, orderID uuid.UUID, idempotencyKey string) (*models.Payment, error)
	ListByOrderID(ctx context.Context, orderID uuid.UUID) ([]models.Payment, error)
	UpdateInitiationResult(
		ctx context.Context,
		id uuid.UUID,
		status models.PaymentStatus,
		providerRef *string,
		rawPayload any,
	) (*models.Payment, error)
	UpdateVerificationResult(
		ctx context.Context,
		id uuid.UUID,
		status models.PaymentStatus,
		providerRef *string,
		failureReason *string,
		rawPayload any,
		verifiedAt time.Time,
	) (*models.Payment, error)
}

// TicketListFilter defines validated pagination and filter criteria for customer ticket queries.
type TicketListFilter struct {
	EventID *uuid.UUID
	Page    int
	Limit   int
}

// TicketSummaryRecord pairs a Ticket with its parent order/event/category context.
type TicketSummaryRecord struct {
	Ticket           models.Ticket
	OrderID          uuid.UUID
	OrderNumber      string
	OrderStatus      models.OrderStatus
	EventID          uuid.UUID
	EventName        string
	EventStartDate   time.Time
	EventEndDate     *time.Time
	EventLocation    string
	TicketCategoryID uuid.UUID
	TicketCategory   string
	UnitPrice        string
	Currency         string
}

// TicketRepository defines persistence, ownership lookup, and check-in lock operations for `tickets`.
type TicketRepository interface {
	CreateBatch(ctx context.Context, tickets []models.Ticket) error
	ListByCustomerID(ctx context.Context, customerID uuid.UUID, filter TicketListFilter) ([]TicketSummaryRecord, int64, error)
	GetDetailByIDAndCustomerID(ctx context.Context, ticketID, customerID uuid.UUID) (*TicketSummaryRecord, error)
	GetSummaryByID(ctx context.Context, ticketID uuid.UUID) (*TicketSummaryRecord, error)
	GetByQRTokenHashForUpdate(ctx context.Context, tokenHash string) (*models.Ticket, uuid.UUID, error)
	GetByTicketNumberForUpdate(ctx context.Context, ticketNumber string) (*models.Ticket, uuid.UUID, error)
	MarkUsedIfValid(ctx context.Context, ticketID uuid.UUID, checkedInAt time.Time) (bool, error)
	LockByOrderIDForUpdate(ctx context.Context, orderID uuid.UUID) ([]models.Ticket, error)
	CancelByOrderID(ctx context.Context, orderID uuid.UUID) (int64, error)
}

// CommissionRepository defines commission rule seeding/resolution and immutable commission record creation.
type CommissionRuleListFilter struct {
	ScopeType *models.CommissionScopeType
	IsActive  *bool
	Page      int
	Limit     int
}

type CommissionRuleRecord struct {
	Rule       models.CommissionRule
	TargetName string
}

type CommissionRepository interface {
	EnsureDefaultGlobalRule(ctx context.Context, defaultRate string) (*models.CommissionRule, error)
	ResolveActiveRule(ctx context.Context, eventID, organizerID uuid.UUID) (*models.CommissionRule, error)
	CreateRecord(ctx context.Context, record *models.CommissionRecord) error
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (*models.CommissionRecord, error)
	ListRules(ctx context.Context, filter CommissionRuleListFilter) ([]CommissionRuleRecord, int64, error)
	GetRuleByID(ctx context.Context, id uuid.UUID) (*CommissionRuleRecord, error)
	GetRuleByIDForUpdate(ctx context.Context, id uuid.UUID) (*models.CommissionRule, error)
	LockRuleTarget(ctx context.Context, scopeType models.CommissionScopeType, organizerID, eventID *uuid.UUID) error
	LockActiveRuleForTarget(ctx context.Context, scopeType models.CommissionScopeType, organizerID, eventID *uuid.UUID) (*models.CommissionRule, error)
	DeactivateRule(ctx context.Context, id uuid.UUID) error
	ActivateRule(ctx context.Context, id uuid.UUID) error
	CreateRule(ctx context.Context, rule *models.CommissionRule) (*models.CommissionRule, error)
	UpdateRuleRate(ctx context.Context, id uuid.UUID, rate string) (*models.CommissionRule, error)
	CountActiveGlobalRules(ctx context.Context) (int64, error)
}

// AdminPaymentListFilter defines validated query criteria for Admin SkyPay payment monitoring.
type AdminPaymentListFilter struct {
	Status  *models.PaymentStatus
	OrderID *uuid.UUID
	Query   string
	From    *time.Time
	To      *time.Time
	Page    int
	Limit   int
}

// AdminPaymentRecord bundles a Payment with its order and event context for Admin monitoring.
type AdminPaymentRecord struct {
	Payment     models.Payment
	OrderNumber string
	OrderStatus models.OrderStatus
	EventID     uuid.UUID
	EventName   string
}

// AdminPaymentQueryRepository defines read-only paginated queries over `payments` for Admin monitoring.
type AdminPaymentQueryRepository interface {
	ListAdminPayments(ctx context.Context, filter AdminPaymentListFilter) ([]AdminPaymentRecord, int64, error)
}

// AnalyticsDateFilter defines optional UTC bounds for dashboard/reporting queries.
type AnalyticsDateFilter struct {
	From *time.Time
	To   *time.Time
}

// OrganizerDashboardSnapshot captures exact integer minor-unit dashboard data scoped to one organizer.
type OrganizerDashboardSnapshot struct {
	TotalEvents            int64
	DraftEvents            int64
	PendingReviewEvents    int64
	ChangesRequestedEvents int64
	ApprovedEvents         int64
	RejectedEvents         int64
	SuspendedEvents        int64
	TotalSold              int64
	TotalAvailable         int64
	TotalReserved          int64
	TotalCheckedIn         int64
	SuccessfulTransactions int64
	GrossSalesCents        int64
	CommissionCents        int64
	NetRevenueCents        int64
	SalesByCategory        []CategorySalesRecord
	EventPerformance       []OrganizerEventPerformanceRecord
	RecentTransactions     []OrganizerRecentTransactionRecord
}

type CategorySalesRecord struct {
	CategoryName string
	TicketsSold  int64
	GrossCents   int64
}

type OrganizerEventPerformanceRecord struct {
	EventID           uuid.UUID
	EventName         string
	Status            models.EventStatus
	Capacity          int
	SoldQuantity      int64
	CheckedInQuantity int64
	AvailableQuantity int64
	NetRevenueCents   int64
}

type OrganizerRecentTransactionRecord struct {
	OrderID          uuid.UUID
	OrderNumber      string
	PaymentReference *string
	EventID          uuid.UUID
	EventName        string
	CategorySummary  string
	Status           models.OrderStatus
	GrossCents       int64
	CommissionCents  int64
	NetCents         int64
	CreatedAt        time.Time
}

// AdminDashboardSnapshot captures platform-wide integer minor-unit metrics for Admin monitoring.
type AdminDashboardSnapshot struct {
	TotalOrganizers             int64
	ApprovedOrganizers          int64
	PendingOrganizers           int64
	RejectedOrganizers          int64
	TotalEvents                 int64
	DraftEvents                 int64
	PendingReviewEvents         int64
	ChangesRequestedEvents      int64
	ApprovedEvents              int64
	RejectedEvents              int64
	SuspendedEvents             int64
	TotalCustomers              int64
	ActiveCustomers             int64
	TotalTicketsSold            int64
	TotalTicketsUsed            int64
	SuccessfulPayments          int64
	FailedPayments              int64
	PendingOrUnknownPayments    int64
	RefundRequiredOrders        int64
	GrossTransactionVolumeCents int64
	PlatformCommissionCents     int64
	NetPayoutLiabilityCents     int64
	VolumeSeries                []VolumeSeriesRecord
	TopOrganizers               []AdminTopOrganizerRecord
	TopEvents                   []AdminTopEventRecord
}

type VolumeSeriesRecord struct {
	Date            string
	GrossCents      int64
	CommissionCents int64
	SuccessfulCount int64
}

type AdminTopOrganizerRecord struct {
	OrganizerID      uuid.UUID
	OrganizationName string
	ApprovedEvents   int64
	TicketsSold      int64
	GrossCents       int64
	CommissionCents  int64
}

type AdminTopEventRecord struct {
	EventID           uuid.UUID
	EventName         string
	Location          string
	OrganizationName  string
	Status            models.EventStatus
	SoldQuantity      int64
	Capacity          int
	CheckedInQuantity int64
	GrossCents        int64
}

// AnalyticsRepository defines aggregated organizer and admin dashboard queries.
type AnalyticsRepository interface {
	GetOrganizerDashboardData(ctx context.Context, organizerID uuid.UUID, filter AnalyticsDateFilter) (*OrganizerDashboardSnapshot, error)
	GetAdminDashboardData(ctx context.Context, filter AnalyticsDateFilter) (*AdminDashboardSnapshot, error)
}

// ReportQueryFilter defines validated scope and filter criteria across the 8 SRS reports.
type ReportQueryFilter struct {
	ReportType  string
	OrganizerID *uuid.UUID
	EventID     *uuid.UUID
	From        *time.Time
	To          *time.Time
	Page        int
	Limit       int
}

// ReportColumnSpec describes one column in a report dataset.
type ReportColumnSpec struct {
	Key   string
	Label string
	Type  string
}

// ReportDataset holds tabular rows, total count, column definitions, and report-level summary values.
type ReportDataset struct {
	Columns []ReportColumnSpec
	Rows    []map[string]any
	Summary map[string]any
	Total   int64
}

// ReportRepository executes read-only SQL queries for all 8 SRS reports.
type ReportRepository interface {
	RunReport(ctx context.Context, filter ReportQueryFilter) (*ReportDataset, error)
}
