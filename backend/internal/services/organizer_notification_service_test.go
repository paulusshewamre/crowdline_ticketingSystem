package services

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/models"
)

func setupOrganizerAndNotificationServices(t *testing.T) (
	*p4MemStore,
	*OrganizerService,
	*NotificationService,
	string,
) {
	t.Helper()

	store := newP4MemStore()
	uploadDir := t.TempDir()
	storageSvc, err := storage.NewLocalStorageService(uploadDir)
	if err != nil {
		t.Fatalf("NewLocalStorageService: %v", err)
	}

	orgSvc, err := NewOrganizerService(
		&p4TxManager{store: store},
		&p4UserRepo{store: store},
		&p4OrganizerRepo{store: store},
		&p4OrganizerDocRepo{store: store},
		&p4NotificationRepo{store: store},
		&p4AuditRepo{store: store},
		storageSvc,
	)
	if err != nil {
		t.Fatalf("NewOrganizerService: %v", err)
	}

	notifSvc, err := NewNotificationService(&p4NotificationRepo{store: store})
	if err != nil {
		t.Fatalf("NewNotificationService: %v", err)
	}

	return store, orgSvc, notifSvc, uploadDir
}

func seedServiceUser(store *p4MemStore, role models.UserRole, email string) models.User {
	u := models.User{
		ID:           uuid.New(),
		FullName:     "Test " + string(role),
		Email:        email,
		PasswordHash: "hash",
		Role:         role,
		IsActive:     true,
		TokenVersion: 1,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	store.mu.Lock()
	store.state.users[u.ID] = u
	store.mu.Unlock()
	return u
}

func TestOrganizerAndNotificationLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, orgSvc, notifSvc, uploadDir := setupOrganizerAndNotificationServices(t)
	orgUser := seedServiceUser(store, models.RoleOrganizer, "org1@abebeevents.et")
	otherOrgUser := seedServiceUser(store, models.RoleOrganizer, "org2@shegerlive.et")
	customerUser := seedServiceUser(store, models.RoleCustomer, "cust@example.et")
	adminUser := seedServiceUser(store, models.RoleAdmin, "admin@crowdline.et")

	// 1. Non-ORGANIZER role cannot create an organizer profile
	_, err := orgSvc.CreateProfile(ctx, customerUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Invalid Role Org",
		ContactEmail:     "cust@example.et",
		ContactPhone:     "+251911000001",
	}, "127.0.0.1")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for CUSTOMER CreateProfile, got %v", err)
	}

	// 2. Organizer creates PENDING profile + duplicate profile returns 409
	created, err := orgSvc.CreateProfile(ctx, orgUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Abebe Events PLC",
		ContactEmail:     "INFO@AbebeEvents.ET",
		ContactPhone:     "+251911456789",
	}, "198.51.100.10")
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	if created.ApprovalStatus != models.ApprovalStatusPending || created.ContactEmail != "info@abebeevents.et" {
		t.Fatalf("unexpected created profile: %+v", created)
	}

	if _, err := orgSvc.CreateProfile(ctx, orgUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Duplicate Org",
		ContactEmail:     "dup@abebeevents.et",
		ContactPhone:     "+251911456789",
	}, "198.51.100.10"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate profile, got %v", err)
	}

	// 3. Upload private PDF document + verify Storage-DB compensation on DB failure
	validPDF := []byte("%PDF-1.7\n1 0 obj << >> endobj\n")

	store.mu.Lock()
	store.failNextDoc = true
	store.mu.Unlock()

	_, compErr := orgSvc.UploadDocument(
		ctx,
		orgUser.ID,
		"Commercial Registration License",
		"license.pdf",
		bytes.NewReader(validPDF),
		int64(len(validPDF)),
		"198.51.100.10",
	)
	if compErr == nil {
		t.Fatalf("expected error on simulated DB failure")
	}
	// Verify compensating delete removed the orphaned file from uploadDir
	entries, err := os.ReadDir(uploadDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected 0 orphan files after compensation, got %d (err=%v)", len(entries), err)
	}

	// Successful upload immediately after rollback confirms failure flag did not re-arm
	docResp, err := orgSvc.UploadDocument(
		ctx,
		orgUser.ID,
		"Commercial Registration License",
		"license.pdf",
		bytes.NewReader(validPDF),
		int64(len(validPDF)),
		"198.51.100.10",
	)
	if err != nil {
		t.Fatalf("UploadDocument: %v", err)
	}
	if docResp.MimeType != "application/pdf" || docResp.FileName != "license.pdf" {
		t.Fatalf("unexpected doc response: %+v", docResp)
	}

	// Cross-organizer download/delete isolation
	_, _ = orgSvc.CreateProfile(ctx, otherOrgUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Sheger Live",
		ContactEmail:     "info@shegerlive.et",
		ContactPhone:     "+251933112233",
	}, "198.51.100.11")

	if _, err := orgSvc.DownloadMyDocument(ctx, otherOrgUser.ID, docResp.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-organizer DownloadMyDocument, got %v", err)
	}
	if err := orgSvc.DeleteMyDocument(ctx, otherOrgUser.ID, docResp.ID, "198.51.100.11"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-organizer DeleteMyDocument, got %v", err)
	}

	// 4. Admin rejects with blank reason -> 400; valid rejection -> REJECTED + notification + audit log
	if _, err := orgSvc.AdminRejectOrganizer(ctx, adminUser.ID, created.ID, "   ", "198.51.100.20"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for blank rejection reason, got %v", err)
	}

	rejected, err := orgSvc.AdminRejectOrganizer(ctx, adminUser.ID, created.ID, "Please attach TIN certificate", "198.51.100.20")
	if err != nil {
		t.Fatalf("AdminRejectOrganizer: %v", err)
	}
	if rejected.ApprovalStatus != models.ApprovalStatusRejected || rejected.RejectionReason == nil || *rejected.RejectionReason != "Please attach TIN certificate" {
		t.Fatalf("unexpected rejected profile: %+v", rejected)
	}

	// Cannot approve an already REJECTED profile without organizer resubmission
	if _, err := orgSvc.AdminApproveOrganizer(ctx, adminUser.ID, created.ID, nil, "198.51.100.20"); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition when approving REJECTED profile, got %v", err)
	}

	// 5. Organizer updates & resubmits -> transitions REJECTED -> PENDING and clears rejection_reason
	resubmitted, err := orgSvc.UpdateMyProfile(ctx, orgUser.ID, dto.UpdateOrganizerProfileRequest{
		OrganizationName: "Abebe Events & Media PLC",
		ContactEmail:     "info@abebeevents.et",
		ContactPhone:     "+251911456789",
	}, "198.51.100.10")
	if err != nil {
		t.Fatalf("UpdateMyProfile resubmission: %v", err)
	}
	if resubmitted.ApprovalStatus != models.ApprovalStatusPending || resubmitted.RejectionReason != nil {
		t.Fatalf("expected PENDING with nil rejection_reason after resubmit, got %+v", resubmitted)
	}

	// 6. Admin approves PENDING profile -> APPROVED + notification + locks further edits/uploads/deletes
	comments := "All legal documents verified"
	approved, err := orgSvc.AdminApproveOrganizer(ctx, adminUser.ID, created.ID, &comments, "198.51.100.20")
	if err != nil {
		t.Fatalf("AdminApproveOrganizer: %v", err)
	}
	if approved.ApprovalStatus != models.ApprovalStatusApproved {
		t.Fatalf("expected APPROVED status, got %s", approved.ApprovalStatus)
	}

	if _, err := orgSvc.UpdateMyProfile(ctx, orgUser.ID, dto.UpdateOrganizerProfileRequest{
		OrganizationName: "Post Approval Edit",
		ContactEmail:     "info@abebeevents.et",
		ContactPhone:     "+251911456789",
	}, "198.51.100.10"); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition on UpdateMyProfile after approval, got %v", err)
	}

	if err := orgSvc.DeleteMyDocument(ctx, orgUser.ID, docResp.ID, "198.51.100.10"); !errors.Is(err, domain.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition on DeleteMyDocument after approval, got %v", err)
	}

	// 7. NotificationService lists 2 unread notifications (REJECTED + APPROVED), enforces ownership, and marks read
	notifList, pageMeta, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{})
	if err != nil {
		t.Fatalf("ListMyNotifications: %v", err)
	}
	if pageMeta.Total != 2 || notifList.UnreadCount != 2 || len(notifList.Notifications) != 2 {
		t.Fatalf("expected 2 unread notifications, got list=%+v meta=%+v", notifList, pageMeta)
	}

	firstNotifID := notifList.Notifications[0].ID

	// Another user cannot mark orgUser's notification read (403 Forbidden)
	if _, err := notifSvc.MarkAsRead(ctx, otherOrgUser.ID, firstNotifID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when other user calls MarkAsRead, got %v", err)
	}

	// Missing notification returns 404 Not Found
	if _, err := notifSvc.MarkAsRead(ctx, orgUser.ID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing notification ID, got %v", err)
	}

	// Owner marks notification read -> unreadCount decrements to 1
	marked, err := notifSvc.MarkAsRead(ctx, orgUser.ID, firstNotifID)
	if err != nil || !marked.IsRead {
		t.Fatalf("MarkAsRead: marked=%+v err=%v", marked, err)
	}

	// Filter by is_read=true and is_read=false
	readList, readMeta, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{IsRead: "true"})
	if err != nil || readMeta.Total != 1 || len(readList.Notifications) != 1 || !readList.Notifications[0].IsRead {
		t.Fatalf("ListMyNotifications(is_read=true): list=%+v meta=%+v err=%v", readList, readMeta, err)
	}

	unreadList, unreadMeta, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{IsRead: "false"})
	if err != nil || unreadMeta.Total != 1 || unreadList.UnreadCount != 1 || len(unreadList.Notifications) != 1 || unreadList.Notifications[0].IsRead {
		t.Fatalf("ListMyNotifications(is_read=false): list=%+v meta=%+v err=%v", unreadList, unreadMeta, err)
	}
}

func TestOrganizerTransactionRollbacksAdminAuthValidationAndConcurrency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, orgSvc, notifSvc, uploadDir := setupOrganizerAndNotificationServices(t)
	orgUser := seedServiceUser(store, models.RoleOrganizer, "org-rollback@abebeevents.et")
	customerUser := seedServiceUser(store, models.RoleCustomer, "cust-not-admin@example.et")
	inactiveAdmin := seedServiceUser(store, models.RoleAdmin, "inactive-admin@crowdline.et")
	store.setUserActive(inactiveAdmin.ID, false)
	adminUser := seedServiceUser(store, models.RoleAdmin, "active-admin@crowdline.et")

	// 1. Audit log failure rolls back CreateProfile cleanly
	store.mu.Lock()
	store.failNextAudit = true
	store.mu.Unlock()

	if _, err := orgSvc.CreateProfile(ctx, orgUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Rollback Org",
		ContactEmail:     "rollback@abebeevents.et",
		ContactPhone:     "+251911999999",
	}, "127.0.0.1"); err == nil {
		t.Fatalf("expected error when audit log creation fails")
	}
	if _, err := orgSvc.GetMyProfile(ctx, orgUser.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected profile creation to roll back on audit failure, got %v", err)
	}

	// Create valid profile now
	created, err := orgSvc.CreateProfile(ctx, orgUser.ID, dto.CreateOrganizerProfileRequest{
		OrganizationName: "Atomic Events PLC",
		ContactEmail:     "atomic@abebeevents.et",
		ContactPhone:     "+251911999999",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}

	// 2. Document validation errors (415 invalid magic bytes, 400 empty, 413 oversized) leave 0 files on disk
	if _, err := orgSvc.UploadDocument(
		ctx,
		orgUser.ID,
		"TIN Certificate",
		"spoof.pdf",
		bytes.NewReader([]byte("<html>not a pdf</html>")),
		22,
		"127.0.0.1",
	); !errors.Is(err, domain.ErrUnsupportedMediaType) {
		t.Fatalf("expected ErrUnsupportedMediaType (415) for spoofed PDF, got %v", err)
	}

	if _, err := orgSvc.UploadDocument(
		ctx,
		orgUser.ID,
		"TIN Certificate",
		"empty.pdf",
		bytes.NewReader(nil),
		0,
		"127.0.0.1",
	); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation (400) for empty file, got %v", err)
	}

	validPDF := []byte("%PDF-1.7\n1 0 obj << >> endobj\n")
	if _, err := orgSvc.UploadDocument(
		ctx,
		orgUser.ID,
		"TIN Certificate",
		"oversized.pdf",
		bytes.NewReader(validPDF),
		storage.MaxDocumentBytes+1,
		"127.0.0.1",
	); !errors.Is(err, domain.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge (413) for oversized file, got %v", err)
	}

	entries, err := os.ReadDir(uploadDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected 0 files in uploadDir after rejected uploads, got %d", len(entries))
	}

	// 3. Service-layer admin authorization rejects non-ADMIN and deactivated ADMIN with 403
	if _, err := orgSvc.AdminApproveOrganizer(ctx, customerUser.ID, created.ID, nil, "127.0.0.1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when CUSTOMER calls AdminApproveOrganizer, got %v", err)
	}
	if _, err := orgSvc.AdminRejectOrganizer(ctx, inactiveAdmin.ID, created.ID, "Valid reason", "127.0.0.1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when deactivated ADMIN calls AdminRejectOrganizer, got %v", err)
	}

	// 4. Audit failure and Notification failure each roll back AdminApproveOrganizer / AdminRejectOrganizer atomically
	store.mu.Lock()
	store.failNextAudit = true
	store.mu.Unlock()
	if _, err := orgSvc.AdminApproveOrganizer(ctx, adminUser.ID, created.ID, nil, "127.0.0.1"); err == nil {
		t.Fatalf("expected error on audit failure during AdminApproveOrganizer")
	}
	current, err := orgSvc.AdminGetOrganizer(ctx, created.ID)
	if err != nil || current.ApprovalStatus != models.ApprovalStatusPending {
		t.Fatalf("expected status to remain PENDING after audit rollback, got %+v", current)
	}

	store.mu.Lock()
	store.failNextNotif = true
	store.mu.Unlock()
	if _, err := orgSvc.AdminRejectOrganizer(ctx, adminUser.ID, created.ID, "Missing registration", "127.0.0.1"); err == nil {
		t.Fatalf("expected error on notification failure during AdminRejectOrganizer")
	}
	current, err = orgSvc.AdminGetOrganizer(ctx, created.ID)
	if err != nil || current.ApprovalStatus != models.ApprovalStatusPending || current.RejectionReason != nil {
		t.Fatalf("expected status to remain PENDING with nil reason after notification rollback, got %+v", current)
	}

	// 5. Pagination & filter validation checks
	if _, _, err := orgSvc.AdminListOrganizers(ctx, dto.AdminOrganizersQuery{Status: "BOGUS"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid status filter, got %v", err)
	}
	if _, _, err := orgSvc.AdminListOrganizers(ctx, dto.AdminOrganizersQuery{Page: -1}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for negative page, got %v", err)
	}
	if _, _, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{Limit: 101}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for limit > 100, got %v", err)
	}
	if _, _, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{IsRead: "invalid"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid is_read filter, got %v", err)
	}

	// 6. Concurrent approval race: exactly one goroutine succeeds and one fails with ErrInvalidStateTransition
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, approveErr := orgSvc.AdminApproveOrganizer(ctx, adminUser.ID, created.ID, nil, "127.0.0.1")
			errs <- approveErr
		}()
	}
	wg.Wait()
	close(errs)

	var successes, conflicts int
	for e := range errs {
		switch {
		case e == nil:
			successes++
		case errors.Is(e, domain.ErrInvalidStateTransition):
			conflicts++
		default:
			t.Fatalf("unexpected concurrent approval error: %v", e)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("expected 1 approval success and 1 state conflict, got successes=%d conflicts=%d", successes, conflicts)
	}

	notifData, _, err := notifSvc.ListMyNotifications(ctx, orgUser.ID, dto.NotificationsQuery{})
	if err != nil || notifData.UnreadCount != 1 || len(notifData.Notifications) != 1 {
		t.Fatalf("expected exactly 1 approval notification after concurrent approvals, got %+v (err=%v)", notifData, err)
	}
}
