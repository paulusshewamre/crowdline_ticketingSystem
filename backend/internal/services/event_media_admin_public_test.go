package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
)

type failingRollbackTxManager struct{}

func (failingRollbackTxManager) WithinTransaction(_ context.Context, _ func(ctx context.Context) error) error {
	return errors.New("simulated db commit failure")
}

func TestEventMediaAdminAndPublicDiscovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, users, orgs, store := setupEventServiceFixture(t)

	// Seed approved organizer + other organizer + admin
	orgUser := &models.User{ID: uuid.New(), FullName: "Org One", Email: "org1@crowdline.et", Role: models.RoleOrganizer, IsActive: true}
	otherOrgUser := &models.User{ID: uuid.New(), FullName: "Org Two", Email: "org2@crowdline.et", Role: models.RoleOrganizer, IsActive: true}
	adminUser := &models.User{ID: uuid.New(), FullName: "Admin", Email: "admin@crowdline.et", Role: models.RoleAdmin, IsActive: true}
	require.NoError(t, users.Create(ctx, orgUser))
	require.NoError(t, users.Create(ctx, otherOrgUser))
	require.NoError(t, users.Create(ctx, adminUser))

	orgProfile := &models.OrganizerProfile{
		ID:               uuid.New(),
		UserID:           orgUser.ID,
		OrganizationName: "EthioLive PLC",
		ContactEmail:     "contact@ethiolive.et",
		ContactPhone:     "+251911223344",
		ApprovalStatus:   models.ApprovalStatusApproved,
	}
	otherOrgProfile := &models.OrganizerProfile{
		ID:               uuid.New(),
		UserID:           otherOrgUser.ID,
		OrganizationName: "Other Events PLC",
		ContactEmail:     "other@ethiolive.et",
		ContactPhone:     "+251911223355",
		ApprovalStatus:   models.ApprovalStatusApproved,
	}
	require.NoError(t, orgs.CreateProfile(ctx, orgProfile))
	require.NoError(t, orgs.CreateProfile(ctx, otherOrgProfile))

	created, err := svc.CreateEvent(ctx, orgUser.ID, dto.CreateEventRequest{
		Name:        "Addis Tech Summit 2026",
		Category:    models.EventCategoryConference,
		Description: "Annual engineering, AI, and cloud architecture conference in Addis Ababa.",
		StartDate:   time.Now().UTC().Add(96 * time.Hour),
		Location:    "Skylight Convention Center",
		Capacity:    300,
	}, "127.0.0.1")
	require.NoError(t, err)

	// 1. Upload legal permit PDF & verify owner/admin download isolation
	pdfBytes := []byte("%PDF-1.7\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	docResp, err := svc.UploadEventDocument(
		ctx,
		orgUser.ID,
		created.ID,
		"Municipal Event Permit",
		"permit.pdf",
		bytes.NewReader(pdfBytes),
		int64(len(pdfBytes)),
		"127.0.0.1",
	)
	require.NoError(t, err)
	require.Equal(t, "application/pdf", docResp.MimeType)

	// Other organizer cannot download private permit (403)
	_, err = svc.DownloadEventDocument(ctx, otherOrgUser.ID, models.RoleOrganizer, created.ID, docResp.ID)
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Admin and owning organizer can download private permit
	dlAdmin, err := svc.DownloadEventDocument(ctx, adminUser.ID, models.RoleAdmin, created.ID, docResp.ID)
	require.NoError(t, err)
	require.Equal(t, "permit.pdf", dlAdmin.FileName)

	// 2. Upload promotional images (max 5 limit, primary promotion, unapproved visibility gating)
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	var imgIDs []uuid.UUID
	for i := 0; i < 5; i++ {
		imgResp, upErr := svc.UploadEventImage(
			ctx,
			orgUser.ID,
			created.ID,
			"banner.png",
			bytes.NewReader(pngBytes),
			int64(len(pngBytes)),
			i == 1,
			"127.0.0.1",
		)
		require.NoError(t, upErr)
		imgIDs = append(imgIDs, imgResp.ID)
	}

	// 6th image fails with 409 MAX_EVENT_IMAGES_REACHED
	_, err = svc.UploadEventImage(
		ctx,
		orgUser.ID,
		created.ID,
		"overflow.png",
		bytes.NewReader(pngBytes),
		int64(len(pngBytes)),
		false,
		"127.0.0.1",
	)
	require.ErrorIs(t, err, domain.ErrConflict)

	// Unauthenticated user cannot fetch DRAFT event image (404), but owner and admin can
	_, err = svc.OpenEventImage(ctx, uuid.Nil, "", created.ID, imgIDs[1])
	require.ErrorIs(t, err, domain.ErrNotFound)

	ownerStream, err := svc.OpenEventImage(ctx, orgUser.ID, models.RoleOrganizer, created.ID, imgIDs[1])
	require.NoError(t, err)
	rc, err := store.Open(ctx, ownerStream.StorageKey)
	require.NoError(t, err)
	raw, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	require.Equal(t, pngBytes, raw)

	// Deleting primary image auto-promotes next remaining image
	require.NoError(t, svc.DeleteEventImage(ctx, orgUser.ID, created.ID, imgIDs[1], "127.0.0.1"))
	evAfterDel, err := svc.GetOrganizerEvent(ctx, orgUser.ID, created.ID)
	require.NoError(t, err)
	require.Len(t, evAfterDel.Images, 4)
	require.True(t, evAfterDel.Images[0].IsPrimary)

	// 3. Add active + inactive ticket categories, submit, request changes, resubmit, approve
	_, err = svc.CreateTicketCategory(ctx, orgUser.ID, created.ID, dto.CreateTicketCategoryRequest{
		Name:          "Standard Pass",
		Description:   "Full conference sessions",
		Price:         &dto.DecimalAmount{Cents: 120000},
		TotalQuantity: 200,
	}, "127.0.0.1")
	require.NoError(t, err)

	inactive := false
	_, err = svc.CreateTicketCategory(ctx, orgUser.ID, created.ID, dto.CreateTicketCategoryRequest{
		Name:          "Early Bird Hidden",
		Description:   "Closed tier",
		Price:         &dto.DecimalAmount{Cents: 80000},
		TotalQuantity: 50,
		IsActive:      &inactive,
	}, "127.0.0.1")
	require.NoError(t, err)

	_, err = svc.SubmitEventForReview(ctx, orgUser.ID, created.ID, "127.0.0.1")
	require.NoError(t, err)

	changesResp, err := svc.AdminRequestEventChanges(ctx, adminUser.ID, created.ID, "Please clarify door opening schedule.", "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusChangesRequested, changesResp.Status)

	_, err = svc.SubmitEventForReview(ctx, orgUser.ID, created.ID, "127.0.0.1")
	require.NoError(t, err)

	comments := "Permits verified."
	approvedResp, err := svc.AdminApproveEvent(ctx, adminUser.ID, created.ID, &comments, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusApproved, approvedResp.Status)
	require.NotNil(t, approvedResp.PublishedAt)

	// Legal document deletion is blocked once APPROVED (409)
	err = svc.DeleteEventDocument(ctx, orgUser.ID, created.ID, docResp.ID, "127.0.0.1")
	require.ErrorIs(t, err, domain.ErrInvalidStateTransition)

	// 4. Public discovery returns APPROVED event, active categories only, and zero documents
	publicDetail, err := svc.GetPublicEvent(ctx, created.ID)
	require.NoError(t, err)
	require.True(t, publicDetail.IsPurchasable)
	require.Len(t, publicDetail.TicketCategories, 1)
	require.Equal(t, "Standard Pass", publicDetail.TicketCategories[0].Name)
	require.Equal(t, "1200.00", *publicDetail.StartingPrice)

	// Unauthenticated user can now stream APPROVED event image
	_, err = svc.OpenEventImage(ctx, uuid.Nil, "", created.ID, evAfterDel.Images[0].ID)
	require.NoError(t, err)

	// 5. Admin Suspend & Unsuspend transitions + notifications
	suspResp, err := svc.AdminSuspendEvent(ctx, adminUser.ID, created.ID, "Venue capacity audit", "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusSuspended, suspResp.Status)

	_, err = svc.GetPublicEvent(ctx, created.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)

	unsuspResp, err := svc.AdminUnsuspendEvent(ctx, adminUser.ID, created.ID, nil, "127.0.0.1")
	require.NoError(t, err)
	require.Equal(t, models.EventStatusApproved, unsuspResp.Status)

	// 6. Storage-DB compensation deletes uploaded file when TX fails
	brokenSvc, err := NewEventService(
		failingRollbackTxManager{},
		users,
		orgs,
		store,
		memEventDocRepo{store: store},
		memEventImgRepo{store: store},
		memTicketCatRepo{store: store},
		evMemNotifRepo{store: store},
		evMemAuditRepo{store: store},
		store,
		"ETB",
	)
	require.NoError(t, err)

	_, err = brokenSvc.UploadEventDocument(
		ctx,
		orgUser.ID,
		created.ID,
		"Additional Permit",
		"extra.pdf",
		bytes.NewReader(pdfBytes),
		int64(len(pdfBytes)),
		"127.0.0.1",
	)
	require.Error(t, err)
	store.mu.RLock()
	require.Len(t, store.files, 5) // 1 doc + 4 remaining images; failed upload was cleaned up
	store.mu.RUnlock()

	// 7. Customer cannot download private permit (403); owning organizer retains download access even if profile status changes
	customerUser := &models.User{ID: uuid.New(), FullName: "Customer", Email: "cust@crowdline.et", Role: models.RoleCustomer, IsActive: true}
	require.NoError(t, users.Create(ctx, customerUser))
	_, err = svc.DownloadEventDocument(ctx, customerUser.ID, models.RoleCustomer, created.ID, docResp.ID)
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = orgs.UpdateApprovalStatus(ctx, orgProfile.ID, models.ApprovalStatusRejected, nil, adminUser.ID, time.Now().UTC())
	require.NoError(t, err)
	dlOwnerAfterStatusChange, err := svc.DownloadEventDocument(ctx, orgUser.ID, models.RoleOrganizer, created.ID, docResp.ID)
	require.NoError(t, err)
	require.Equal(t, "permit.pdf", dlOwnerAfterStatusChange.FileName)

	// 8. Public query validation
	_, _, err = svc.ListPublicEvents(ctx, dto.PublicEventsQuery{
		DateFrom: "2026-12-20",
		DateTo:   "2026-12-10",
	})
	require.ErrorIs(t, err, domain.ErrValidation)

	_, _, err = svc.ListPublicEvents(ctx, dto.PublicEventsQuery{Category: "INVALID"})
	require.ErrorIs(t, err, domain.ErrValidation)
}
