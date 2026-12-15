package repositories

import (
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

func openPhase4RepoTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://crowdline_test:crowdline_test_local@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, dsn, database.PoolConfig{
		MaxOpenConns:           5,
		MaxIdleConns:           2,
		ConnMaxLifetimeMinutes: 5,
		ConnMaxIdleTimeMinutes: 2,
	})
	if err != nil {
		if strings.EqualFold(os.Getenv("CI"), "true") || strings.EqualFold(os.Getenv("REQUIRE_TEST_DB"), "true") {
			t.Fatalf("PostgreSQL test database is required in CI/strict mode but unavailable: %v", err)
		}
		t.Skipf("PostgreSQL test database unavailable (%v); skipping Postgres repository test", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB(): %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	return db
}

func TestNormalizePaginationOverflowGuard(t *testing.T) {
	t.Parallel()

	page, limit, offset, err := normalizePagination(0, 0)
	if err != nil || page != 1 || limit != 20 || offset != 0 {
		t.Fatalf("unexpected defaults: page=%d limit=%d offset=%d err=%v", page, limit, offset, err)
	}

	_, _, _, err = normalizePagination(math.MaxInt, 20)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation on integer overflow page, got %v", err)
	}
}

func TestPhase4PostgresRepositories(t *testing.T) {
	db := openPhase4RepoTestDB(t)
	ctx := context.Background()

	userRepo := NewUserRepository(db)
	orgRepo := NewOrganizerRepository(db)
	docRepo := NewOrganizerDocumentRepository(db)
	notifRepo := NewNotificationRepository(db)
	txMgr := database.NewTransactionManager(db)

	suffix := uuid.NewString()[:8]
	orgUser := &models.User{
		FullName:     "Abebe Events Owner " + suffix,
		Email:        "owner-" + suffix + "@abebeevents.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleOrganizer,
		IsActive:     true,
		TokenVersion: 1,
	}
	otherUser := &models.User{
		FullName:     "Other User " + suffix,
		Email:        "other-" + suffix + "@abebeevents.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleOrganizer,
		IsActive:     true,
		TokenVersion: 1,
	}
	adminUser := &models.User{
		FullName:     "Admin Reviewer " + suffix,
		Email:        "admin-" + suffix + "@crowdline.et",
		PasswordHash: "$2a$10$7EqJtq98hPqEX7fNZaFWoO5l9r6h9x8x8x8x8x8x8x8x8x8x8x8x8",
		Role:         models.RoleAdmin,
		IsActive:     true,
		TokenVersion: 1,
	}
	for _, u := range []*models.User{orgUser, otherUser, adminUser} {
		if err := userRepo.Create(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.Email, err)
		}
	}

	var createdProfileID uuid.UUID
	t.Cleanup(func() {
		if createdProfileID != uuid.Nil {
			_ = db.Exec("DELETE FROM organizer_documents WHERE organizer_id = ?", createdProfileID).Error
			_ = db.Exec("DELETE FROM organizer_profiles WHERE id = ?", createdProfileID).Error
		}
		_ = db.Exec("DELETE FROM notifications WHERE user_id IN (?, ?, ?)", orgUser.ID, otherUser.ID, adminUser.ID).Error
		_ = db.Exec("DELETE FROM users WHERE id IN (?, ?, ?)", orgUser.ID, otherUser.ID, adminUser.ID).Error
	})

	// 1. Create organizer profile & verify unique user_id conflict (409)
	regNum := "ET-100_" + suffix
	orgType := "PLC"
	profile := &models.OrganizerProfile{
		UserID:             orgUser.ID,
		OrganizationName:   "Abebe 100% Events " + suffix,
		OrganizationType:   &orgType,
		RegistrationNumber: &regNum,
		ContactEmail:       "contact-" + suffix + "@abebeevents.et",
		ContactPhone:       "+251911456789",
		ApprovalStatus:     models.ApprovalStatusPending,
	}
	if err := orgRepo.CreateProfile(ctx, profile); err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	createdProfileID = profile.ID

	dup := &models.OrganizerProfile{
		UserID:           orgUser.ID,
		OrganizationName: "Duplicate Org",
		ContactEmail:     "dup@abebeevents.et",
		ContactPhone:     "+251911000000",
		ApprovalStatus:   models.ApprovalStatusPending,
	}
	if err := orgRepo.CreateProfile(ctx, dup); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate user_id, got %v", err)
	}

	// 2. OrganizerDocument ownership-scoped CRUD
	doc := &models.OrganizerDocument{
		OrganizerID:  profile.ID,
		DocumentType: "Commercial Registration License",
		FileName:     "license.pdf",
		StorageKey:   uuid.NewString() + ".pdf",
		MimeType:     "application/pdf",
		FileSize:     2048,
	}
	if err := docRepo.Create(ctx, doc); err != nil {
		t.Fatalf("docRepo.Create: %v", err)
	}

	// Wrong organizerID cannot fetch or delete the document
	wrongOrganizerID := uuid.New()
	if _, err := docRepo.GetByIDAndOrganizerID(ctx, doc.ID, wrongOrganizerID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for wrong organizerID on GetByIDAndOrganizerID, got %v", err)
	}
	if err := docRepo.DeleteByIDAndOrganizerID(ctx, doc.ID, wrongOrganizerID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for wrong organizerID on DeleteByIDAndOrganizerID, got %v", err)
	}

	gotDoc, err := docRepo.GetByIDAndOrganizerID(ctx, doc.ID, profile.ID)
	if err != nil || gotDoc.ID != doc.ID {
		t.Fatalf("GetByIDAndOrganizerID: doc=%+v err=%v", gotDoc, err)
	}

	// 3. Admin List with ILIKE wildcard escaping ('100%') and document count
	pendingStatus := models.ApprovalStatusPending
	records, total, err := orgRepo.List(ctx, OrganizerListFilter{
		Status: &pendingStatus,
		Query:  "100% Events " + suffix,
		Page:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("orgRepo.List: %v", err)
	}
	if total != 1 || len(records) != 1 || records[0].DocumentCount != 1 {
		t.Fatalf("unexpected admin list result: total=%d records=%+v", total, records)
	}

	// 4. Row-locked approval transition inside transaction + invalid second transition guard
	now := time.Now().UTC().Truncate(time.Microsecond)
	reason := "Missing TIN certificate"
	if err := txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := orgRepo.GetByIDForUpdate(txCtx, profile.ID)
		if lockErr != nil {
			return lockErr
		}
		updated, updErr := orgRepo.UpdateApprovalStatus(txCtx, locked.ID, models.ApprovalStatusRejected, &reason, adminUser.ID, now)
		if updErr != nil {
			return updErr
		}
		if updated.ApprovalStatus != models.ApprovalStatusRejected {
			t.Fatalf("unexpected status: %s", updated.ApprovalStatus)
		}
		return nil
	}); err != nil {
		t.Fatalf("rejection transaction failed: %v", err)
	}

	// Calling UpdateApprovalStatus again on non-PENDING profile must return ErrInvalidStateTransition
	if _, err := orgRepo.UpdateApprovalStatus(ctx, profile.ID, models.ApprovalStatusApproved, nil, adminUser.ID, now); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition on non-PENDING profile, got %v", err)
	}

	// Resubmit clears rejection_reason, reviewed_by, reviewed_at
	resubmitted, err := orgRepo.UpdateProfile(ctx, &models.OrganizerProfile{
		ID:                 profile.ID,
		OrganizationName:   "Abebe Events PLC " + suffix,
		OrganizationType:   &orgType,
		RegistrationNumber: &regNum,
		ContactEmail:       "contact-" + suffix + "@abebeevents.et",
		ContactPhone:       "+251911456789",
		ApprovalStatus:     models.ApprovalStatusPending,
	})
	if err != nil {
		t.Fatalf("UpdateProfile resubmission: %v", err)
	}
	if resubmitted.ApprovalStatus != models.ApprovalStatusPending || resubmitted.RejectionReason != nil || resubmitted.ReviewedBy != nil || resubmitted.ReviewedAt != nil {
		t.Fatalf("expected cleared review metadata on resubmission, got %+v", resubmitted)
	}

	// Delete document scoped by organizerID
	if err := docRepo.DeleteByIDAndOrganizerID(ctx, doc.ID, profile.ID); err != nil {
		t.Fatalf("docRepo.DeleteByIDAndOrganizerID: %v", err)
	}

	// 5. NotificationRepository ownership-scoped MarkReadByID & unread count
	n1 := &models.Notification{
		UserID:  orgUser.ID,
		Title:   "Application Rejected",
		Message: "Please upload your TIN certificate.",
		Type:    models.NotificationTypeOrganizerRejected,
		IsRead:  false,
	}
	if err := notifRepo.Create(ctx, n1); err != nil {
		t.Fatalf("notifRepo.Create n1: %v", err)
	}

	// Another user cannot read or mark n1 as read
	if _, err := notifRepo.GetByIDAndUserID(ctx, n1.ID, otherUser.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for otherUser on GetByIDAndUserID, got %v", err)
	}
	if _, err := notifRepo.MarkReadByID(ctx, n1.ID, otherUser.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for otherUser on MarkReadByID, got %v", err)
	}
	if _, err := notifRepo.MarkReadByID(ctx, uuid.New(), orgUser.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing notification ID, got %v", err)
	}

	marked, err := notifRepo.MarkReadByID(ctx, n1.ID, orgUser.ID)
	if err != nil || !marked.IsRead {
		t.Fatalf("MarkReadByID: marked=%+v err=%v", marked, err)
	}

	unreadAfter, err := notifRepo.CountUnreadByUserID(ctx, orgUser.ID)
	if err != nil || unreadAfter != 0 {
		t.Fatalf("expected 0 unread notifications after MarkReadByID, got %d (err=%v)", unreadAfter, err)
	}
}
