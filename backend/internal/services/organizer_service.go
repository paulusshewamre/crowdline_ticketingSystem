package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

const (
	defaultOrganizersPage  = 1
	defaultOrganizersLimit = 20
	maxOrganizersLimit     = 100
)

// OrganizerService implements FR-03 (organizer onboarding & private legal documents),
// FR-04 (admin organizer review workflow), FR-16 (approval/rejection notifications),
// FR-18 (audit logging), and §18.2 (Storage-DB compensation protocol).
type OrganizerService struct {
	txManager     repositories.TransactionManager
	userRepo      repositories.UserRepository
	organizerRepo repositories.OrganizerRepository
	docRepo       repositories.OrganizerDocumentRepository
	notifRepo     repositories.NotificationRepository
	auditRepo     repositories.AuditLogRepository
	storage       storage.StorageService
	logger        *slog.Logger
	now           func() time.Time
}

// NewOrganizerService constructs an OrganizerService after validating its required dependencies.
func NewOrganizerService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	organizerRepo repositories.OrganizerRepository,
	docRepo repositories.OrganizerDocumentRepository,
	notifRepo repositories.NotificationRepository,
	auditRepo repositories.AuditLogRepository,
	storageSvc storage.StorageService,
) (*OrganizerService, error) {
	if txManager == nil {
		return nil, fmt.Errorf("txManager cannot be nil")
	}
	if userRepo == nil {
		return nil, fmt.Errorf("userRepo cannot be nil")
	}
	if organizerRepo == nil {
		return nil, fmt.Errorf("organizerRepo cannot be nil")
	}
	if docRepo == nil {
		return nil, fmt.Errorf("docRepo cannot be nil")
	}
	if notifRepo == nil {
		return nil, fmt.Errorf("notifRepo cannot be nil")
	}
	if auditRepo == nil {
		return nil, fmt.Errorf("auditRepo cannot be nil")
	}
	if storageSvc == nil {
		return nil, fmt.Errorf("storageSvc cannot be nil")
	}

	return &OrganizerService{
		txManager:     txManager,
		userRepo:      userRepo,
		organizerRepo: organizerRepo,
		docRepo:       docRepo,
		notifRepo:     notifRepo,
		auditRepo:     auditRepo,
		storage:       storageSvc,
		logger:        slog.Default(),
		now:           time.Now,
	}, nil
}

// SetLogger overrides the structured logger used for operational and storage-reconciliation errors.
func (s *OrganizerService) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

func (s *OrganizerService) verifyActiveAdmin(ctx context.Context, adminID uuid.UUID) error {
	if adminID == uuid.Nil {
		return domain.ErrUnauthorized
	}

	adminUser, err := s.userRepo.GetByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	}
	if adminUser.Role != models.RoleAdmin {
		return domain.NewError(
			domain.ErrForbidden,
			"FORBIDDEN",
			"Administrator privileges are required for this action",
			nil,
		)
	}
	if !adminUser.IsActive {
		return domain.NewError(
			domain.ErrForbidden,
			"ACCOUNT_DEACTIVATED",
			"Administrator account is deactivated",
			nil,
		)
	}
	return nil
}

// CreateProfile creates an initial PENDING organizer profile for an authenticated ORGANIZER user (§15.2).
func (s *OrganizerService) CreateProfile(
	ctx context.Context,
	userID uuid.UUID,
	req dto.CreateOrganizerProfileRequest,
	ipAddress string,
) (dto.OrganizerProfileResponse, error) {
	if userID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.ErrUnauthorized
	}

	orgName := strings.TrimSpace(req.OrganizationName)
	if len(orgName) < 2 || len(orgName) > 200 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZATION_NAME",
			"Organization name must be between 2 and 200 characters",
			map[string]string{"field": "organization_name"},
		)
	}

	contactEmail := strings.ToLower(strings.TrimSpace(req.ContactEmail))
	if contactEmail == "" || len(contactEmail) > 255 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CONTACT_EMAIL",
			"Contact email is required",
			map[string]string{"field": "contact_email"},
		)
	}

	contactPhone := strings.TrimSpace(req.ContactPhone)
	if len(contactPhone) < 5 || len(contactPhone) > 30 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CONTACT_PHONE",
			"Contact phone must be between 5 and 30 characters",
			map[string]string{"field": "contact_phone"},
		)
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return dto.OrganizerProfileResponse{}, domain.ErrUnauthorized
		}
		return dto.OrganizerProfileResponse{}, err
	}
	if user.Role != models.RoleOrganizer {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrForbidden,
			"FORBIDDEN",
			"Only organizer accounts can create an organizer profile",
			nil,
		)
	}
	if !user.IsActive {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrForbidden,
			"ACCOUNT_DEACTIVATED",
			"Your account has been deactivated",
			nil,
		)
	}

	profile := &models.OrganizerProfile{
		UserID:             userID,
		OrganizationName:   orgName,
		OrganizationType:   trimOptionalPtr(req.OrganizationType),
		RegistrationNumber: trimOptionalPtr(req.RegistrationNumber),
		ContactEmail:       contactEmail,
		ContactPhone:       contactPhone,
		Address:            trimOptionalPtr(req.Address),
		ApprovalStatus:     models.ApprovalStatusPending,
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if createErr := s.organizerRepo.CreateProfile(txCtx, profile); createErr != nil {
			return createErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"organizer_id":      profile.ID.String(),
			"organization_name": profile.OrganizationName,
			"approval_status":   profile.ApprovalStatus,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "ORGANIZER_PROFILE_CREATED",
			EntityType: "organizer_profile",
			EntityID:   &profile.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	return dto.ToOrganizerProfileResponse(profile, nil, nil, nil), nil
}

// GetMyProfile retrieves the authenticated organizer's profile and uploaded documents (§15.2).
func (s *OrganizerService) GetMyProfile(ctx context.Context, userID uuid.UUID) (dto.OrganizerProfileResponse, error) {
	if userID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.ErrUnauthorized
	}

	profile, err := s.organizerRepo.GetByUserID(ctx, userID)
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	docs, err := s.docRepo.ListByOrganizerID(ctx, profile.ID)
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	return dto.ToOrganizerProfileResponse(profile, docs, nil, nil), nil
}

// UpdateMyProfile updates an organizer's PENDING profile or resubmits a REJECTED profile back to PENDING (§15.2).
// Approved profiles cannot be edited directly (409 INVALID_STATE_TRANSITION).
func (s *OrganizerService) UpdateMyProfile(
	ctx context.Context,
	userID uuid.UUID,
	req dto.UpdateOrganizerProfileRequest,
	ipAddress string,
) (dto.OrganizerProfileResponse, error) {
	if userID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.ErrUnauthorized
	}

	orgName := strings.TrimSpace(req.OrganizationName)
	if len(orgName) < 2 || len(orgName) > 200 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZATION_NAME",
			"Organization name must be between 2 and 200 characters",
			map[string]string{"field": "organization_name"},
		)
	}

	contactEmail := strings.ToLower(strings.TrimSpace(req.ContactEmail))
	if contactEmail == "" || len(contactEmail) > 255 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CONTACT_EMAIL",
			"Contact email is required",
			map[string]string{"field": "contact_email"},
		)
	}

	contactPhone := strings.TrimSpace(req.ContactPhone)
	if len(contactPhone) < 5 || len(contactPhone) > 30 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CONTACT_PHONE",
			"Contact phone must be between 5 and 30 characters",
			map[string]string{"field": "contact_phone"},
		)
	}

	var updated *models.OrganizerProfile

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.organizerRepo.GetByUserIDForUpdate(txCtx, userID)
		if lockErr != nil {
			return lockErr
		}

		if locked.ApprovalStatus == models.ApprovalStatusApproved {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Approved organizer profiles cannot be modified",
				map[string]any{"current_status": locked.ApprovalStatus},
			)
		}

		previousStatus := locked.ApprovalStatus
		action := "ORGANIZER_PROFILE_UPDATED"
		if locked.ApprovalStatus == models.ApprovalStatusRejected {
			action = "ORGANIZER_PROFILE_RESUBMITTED"
		}

		locked.OrganizationName = orgName
		locked.OrganizationType = trimOptionalPtr(req.OrganizationType)
		locked.RegistrationNumber = trimOptionalPtr(req.RegistrationNumber)
		locked.ContactEmail = contactEmail
		locked.ContactPhone = contactPhone
		locked.Address = trimOptionalPtr(req.Address)
		locked.ApprovalStatus = models.ApprovalStatusPending
		locked.RejectionReason = nil
		locked.ReviewedBy = nil
		locked.ReviewedAt = nil

		saved, updErr := s.organizerRepo.UpdateProfile(txCtx, locked)
		if updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"organizer_id":      saved.ID.String(),
			"previous_status":   previousStatus,
			"approval_status":   saved.ApprovalStatus,
			"organization_name": saved.OrganizationName,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     action,
			EntityType: "organizer_profile",
			EntityID:   &saved.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		updated = saved
		return nil
	})
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	docs, err := s.docRepo.ListByOrganizerID(ctx, updated.ID)
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	return dto.ToOrganizerProfileResponse(updated, docs, nil, nil), nil
}

// UploadDocument validates and stores a private legal document for a PENDING or REJECTED organizer,
// applying Storage-DB compensation (§18.2) if the database transaction fails.
// Note: Uploading a document to a REJECTED profile keeps the profile REJECTED until UpdateMyProfile is called to resubmit.
func (s *OrganizerService) UploadDocument(
	ctx context.Context,
	userID uuid.UUID,
	documentType string,
	fileName string,
	reader io.Reader,
	declaredSize int64,
	ipAddress string,
) (dto.OrganizerDocumentResponse, error) {
	if userID == uuid.Nil {
		return dto.OrganizerDocumentResponse{}, domain.ErrUnauthorized
	}

	trimmedDocType := strings.TrimSpace(documentType)
	if len(trimmedDocType) < 2 || len(trimmedDocType) > 100 {
		return dto.OrganizerDocumentResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_DOCUMENT_TYPE",
			"document_type must be between 2 and 100 characters",
			map[string]string{"field": "document_type"},
		)
	}

	cleanFileName := strings.TrimSpace(filepath.Base(fileName))
	if cleanFileName == "" || cleanFileName == "." || cleanFileName == ".." || len(cleanFileName) > 255 {
		return dto.OrganizerDocumentResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_FILE_NAME",
			"A valid file name is required",
			map[string]string{"field": "file"},
		)
	}

	profile, err := s.organizerRepo.GetByUserID(ctx, userID)
	if err != nil {
		return dto.OrganizerDocumentResponse{}, err
	}
	if profile.ApprovalStatus == models.ApprovalStatusApproved {
		return dto.OrganizerDocumentResponse{}, domain.NewError(
			domain.ErrInvalidStateTransition,
			"INVALID_STATE_TRANSITION",
			"Documents cannot be uploaded once an organizer profile is approved",
			map[string]any{"current_status": profile.ApprovalStatus},
		)
	}

	validated, err := storage.ValidateDocumentUpload(cleanFileName, declaredSize, reader)
	if err != nil {
		return dto.OrganizerDocumentResponse{}, err
	}

	storageKey := uuid.NewString() + validated.Extension
	writtenBytes, err := s.storage.Save(ctx, storageKey, validated.Reader)
	if err != nil {
		return dto.OrganizerDocumentResponse{}, err
	}

	doc := &models.OrganizerDocument{
		OrganizerID:  profile.ID,
		DocumentType: trimmedDocType,
		FileName:     cleanFileName,
		StorageKey:   storageKey,
		MimeType:     validated.MimeType,
		FileSize:     writtenBytes,
	}

	txErr := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.organizerRepo.GetByUserIDForUpdate(txCtx, userID)
		if lockErr != nil {
			return lockErr
		}
		if locked.ApprovalStatus == models.ApprovalStatusApproved {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Documents cannot be uploaded once an organizer profile is approved",
				map[string]any{"current_status": locked.ApprovalStatus},
			)
		}

		doc.OrganizerID = locked.ID
		if createErr := s.docRepo.Create(txCtx, doc); createErr != nil {
			return createErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"organizer_id":  locked.ID.String(),
			"document_id":   doc.ID.String(),
			"document_type": doc.DocumentType,
			"file_name":     doc.FileName,
			"mime_type":     doc.MimeType,
			"file_size":     doc.FileSize,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "ORGANIZER_DOCUMENT_UPLOADED",
			EntityType: "organizer_document",
			EntityID:   &doc.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if txErr != nil {
		// Compensating storage cleanup (§18.2): use Background context so orphan files are deleted even if request ctx cancelled.
		if delErr := s.storage.Delete(context.Background(), storageKey); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"compensating storage delete failed after document upload transaction rollback",
				"storage_key", storageKey,
				"organizer_id", profile.ID.String(),
				"error", delErr,
			)
		}
		return dto.OrganizerDocumentResponse{}, txErr
	}

	return dto.ToOrganizerDocumentResponse(doc), nil
}

// DownloadMyDocument verifies organizer ownership and returns private storage metadata for binary streaming.
func (s *OrganizerService) DownloadMyDocument(
	ctx context.Context,
	userID uuid.UUID,
	docID uuid.UUID,
) (dto.DocumentDownloadResult, error) {
	if userID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.ErrUnauthorized
	}
	if docID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_DOCUMENT_ID",
			"Document ID must be a valid UUID",
			map[string]string{"field": "docId"},
		)
	}

	profile, err := s.organizerRepo.GetByUserID(ctx, userID)
	if err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	doc, err := s.docRepo.GetByIDAndOrganizerID(ctx, docID, profile.ID)
	if err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	return dto.DocumentDownloadResult{
		FileName:   doc.FileName,
		MimeType:   doc.MimeType,
		FileSize:   doc.FileSize,
		StorageKey: doc.StorageKey,
	}, nil
}

// DeleteMyDocument deletes a private legal document for a PENDING or REJECTED organizer
// and removes the underlying file after the DB transaction commits (§18.2).
func (s *OrganizerService) DeleteMyDocument(
	ctx context.Context,
	userID uuid.UUID,
	docID uuid.UUID,
	ipAddress string,
) error {
	if userID == uuid.Nil {
		return domain.ErrUnauthorized
	}
	if docID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_DOCUMENT_ID",
			"Document ID must be a valid UUID",
			map[string]string{"field": "docId"},
		)
	}

	var storageKeyToDelete string
	var organizerID uuid.UUID

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.organizerRepo.GetByUserIDForUpdate(txCtx, userID)
		if lockErr != nil {
			return lockErr
		}

		if locked.ApprovalStatus == models.ApprovalStatusApproved {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Documents cannot be deleted once an organizer profile is approved",
				map[string]any{"current_status": locked.ApprovalStatus},
			)
		}

		doc, docErr := s.docRepo.GetByIDAndOrganizerID(txCtx, docID, locked.ID)
		if docErr != nil {
			return docErr
		}

		if delErr := s.docRepo.DeleteByIDAndOrganizerID(txCtx, docID, locked.ID); delErr != nil {
			return delErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"organizer_id":  locked.ID.String(),
			"document_id":   doc.ID.String(),
			"document_type": doc.DocumentType,
			"file_name":     doc.FileName,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "ORGANIZER_DOCUMENT_DELETED",
			EntityType: "organizer_document",
			EntityID:   &doc.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		storageKeyToDelete = doc.StorageKey
		organizerID = locked.ID
		return nil
	})
	if err != nil {
		return err
	}

	if storageKeyToDelete != "" {
		if delErr := s.storage.Delete(context.Background(), storageKeyToDelete); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"post-commit storage delete failed for deleted organizer document",
				"storage_key", storageKeyToDelete,
				"organizer_id", organizerID.String(),
				"document_id", docID.String(),
				"error", delErr,
			)
		}
	}

	return nil
}

// AdminListOrganizers returns a paginated, filterable list of organizer applications for administrators (§15.2).
func (s *OrganizerService) AdminListOrganizers(
	ctx context.Context,
	query dto.AdminOrganizersQuery,
) ([]dto.OrganizerProfileResponse, dto.Pagination, error) {
	page := query.Page
	if page == 0 {
		page = defaultOrganizersPage
	} else if page < 0 {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page must be greater than or equal to 1",
			map[string]string{"field": "page"},
		)
	}

	limit := query.Limit
	if limit == 0 {
		limit = defaultOrganizersLimit
	} else if limit < 0 || limit > maxOrganizersLimit {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_LIMIT",
			fmt.Sprintf("Limit must be between 1 and %d", maxOrganizersLimit),
			map[string]string{"field": "limit"},
		)
	}

	var statusPtr *models.ApprovalStatus
	if rawStatus := strings.ToUpper(strings.TrimSpace(query.Status)); rawStatus != "" {
		status := models.ApprovalStatus(rawStatus)
		if !status.IsValid() {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_STATUS_FILTER",
				"Status filter must be PENDING, APPROVED, or REJECTED",
				map[string]string{"field": "status"},
			)
		}
		statusPtr = &status
	}

	records, total, err := s.organizerRepo.List(ctx, repositories.OrganizerListFilter{
		Status: statusPtr,
		Query:  strings.TrimSpace(query.Query),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	items := make([]dto.OrganizerProfileResponse, 0, len(records))
	for i := range records {
		rec := &records[i]
		docCount := rec.DocumentCount
		var owner *dto.OrganizerOwnerSummary
		if rec.OwnerID != uuid.Nil {
			owner = &dto.OrganizerOwnerSummary{
				ID:       rec.OwnerID,
				FullName: rec.OwnerFullName,
				Email:    rec.OwnerEmail,
			}
		}
		items = append(items, dto.ToOrganizerProfileResponse(&rec.Profile, nil, &docCount, owner))
	}

	var totalPages int64
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}

	return items, dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// AdminGetOrganizer retrieves full organizer profile details, owner summary, and private document metadata (§15.2).
func (s *OrganizerService) AdminGetOrganizer(
	ctx context.Context,
	organizerID uuid.UUID,
) (dto.OrganizerProfileResponse, error) {
	if organizerID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZER_ID",
			"Organizer ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	rec, err := s.organizerRepo.GetAdminDetailByID(ctx, organizerID)
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	docs, err := s.docRepo.ListByOrganizerID(ctx, organizerID)
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	docCount := int64(len(docs))
	var owner *dto.OrganizerOwnerSummary
	if rec.OwnerID != uuid.Nil {
		owner = &dto.OrganizerOwnerSummary{
			ID:       rec.OwnerID,
			FullName: rec.OwnerFullName,
			Email:    rec.OwnerEmail,
		}
	}

	return dto.ToOrganizerProfileResponse(&rec.Profile, docs, &docCount, owner), nil
}

// AdminDownloadDocument returns storage metadata for an admin downloading an organizer's legal document.
func (s *OrganizerService) AdminDownloadDocument(
	ctx context.Context,
	organizerID uuid.UUID,
	docID uuid.UUID,
) (dto.DocumentDownloadResult, error) {
	if organizerID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZER_ID",
			"Organizer ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}
	if docID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_DOCUMENT_ID",
			"Document ID must be a valid UUID",
			map[string]string{"field": "docId"},
		)
	}

	if _, err := s.organizerRepo.GetByID(ctx, organizerID); err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	doc, err := s.docRepo.GetByIDAndOrganizerID(ctx, docID, organizerID)
	if err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	return dto.DocumentDownloadResult{
		FileName:   doc.FileName,
		MimeType:   doc.MimeType,
		FileSize:   doc.FileSize,
		StorageKey: doc.StorageKey,
	}, nil
}

// AdminApproveOrganizer transitions a PENDING organizer profile to APPROVED, records an immutable audit log,
// and dispatches an in-app notification atomically (§15.2, FR-04, FR-16, FR-18).
func (s *OrganizerService) AdminApproveOrganizer(
	ctx context.Context,
	adminID uuid.UUID,
	organizerID uuid.UUID,
	comments *string,
	ipAddress string,
) (dto.OrganizerProfileResponse, error) {
	if err := s.verifyActiveAdmin(ctx, adminID); err != nil {
		return dto.OrganizerProfileResponse{}, err
	}
	if organizerID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZER_ID",
			"Organizer ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedComments := trimOptionalPtr(comments)

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.organizerRepo.GetByIDForUpdate(txCtx, organizerID)
		if lockErr != nil {
			return lockErr
		}

		if locked.ApprovalStatus != models.ApprovalStatusPending {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only PENDING organizer applications can be approved",
				map[string]any{"current_status": locked.ApprovalStatus},
			)
		}

		now := s.now().UTC()
		if _, updErr := s.organizerRepo.UpdateApprovalStatus(
			txCtx,
			organizerID,
			models.ApprovalStatusApproved,
			nil,
			adminID,
			now,
		); updErr != nil {
			return updErr
		}

		auditPayload := map[string]any{
			"organizer_id":      organizerID.String(),
			"organization_name": locked.OrganizationName,
			"previous_status":   models.ApprovalStatusPending,
			"approval_status":   models.ApprovalStatusApproved,
		}
		if trimmedComments != nil {
			auditPayload["comments"] = *trimmedComments
		}
		details, marshalErr := json.Marshal(auditPayload)
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &adminID,
			Action:     "ORGANIZER_APPROVED",
			EntityType: "organizer_profile",
			EntityID:   &organizerID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		notifMsg := fmt.Sprintf("Your organizer application for %s has been approved. You can now create and manage events.", locked.OrganizationName)
		if trimmedComments != nil {
			notifMsg = fmt.Sprintf("%s Reviewer notes: %s", notifMsg, *trimmedComments)
		}

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID:  locked.UserID,
			Title:   "Organizer Application Approved",
			Message: notifMsg,
			Type:    models.NotificationTypeOrganizerApproved,
			IsRead:  false,
		})
	})
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	return s.AdminGetOrganizer(ctx, organizerID)
}

// AdminRejectOrganizer transitions a PENDING organizer profile to REJECTED with a mandatory reason,
// records an immutable audit log, and dispatches an in-app notification atomically (§15.2, FR-04, FR-16, FR-18).
func (s *OrganizerService) AdminRejectOrganizer(
	ctx context.Context,
	adminID uuid.UUID,
	organizerID uuid.UUID,
	reason string,
	ipAddress string,
) (dto.OrganizerProfileResponse, error) {
	if err := s.verifyActiveAdmin(ctx, adminID); err != nil {
		return dto.OrganizerProfileResponse{}, err
	}
	if organizerID == uuid.Nil {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_ORGANIZER_ID",
			"Organizer ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedReason := strings.TrimSpace(reason)
	if len(trimmedReason) < 3 || len(trimmedReason) > 1000 {
		return dto.OrganizerProfileResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_REJECTION_REASON",
			"Rejection reason must be between 3 and 1000 characters",
			map[string]string{"field": "reason"},
		)
	}

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.organizerRepo.GetByIDForUpdate(txCtx, organizerID)
		if lockErr != nil {
			return lockErr
		}

		if locked.ApprovalStatus != models.ApprovalStatusPending {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only PENDING organizer applications can be rejected",
				map[string]any{"current_status": locked.ApprovalStatus},
			)
		}

		now := s.now().UTC()
		if _, updErr := s.organizerRepo.UpdateApprovalStatus(
			txCtx,
			organizerID,
			models.ApprovalStatusRejected,
			&trimmedReason,
			adminID,
			now,
		); updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"organizer_id":      organizerID.String(),
			"organization_name": locked.OrganizationName,
			"previous_status":   models.ApprovalStatusPending,
			"approval_status":   models.ApprovalStatusRejected,
			"rejection_reason":  trimmedReason,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &adminID,
			Action:     "ORGANIZER_REJECTED",
			EntityType: "organizer_profile",
			EntityID:   &organizerID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		notifMsg := fmt.Sprintf(
			"Your organizer application for %s was rejected. Reason: %s. Please update your details or documents and resubmit for review.",
			locked.OrganizationName,
			trimmedReason,
		)

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID:  locked.UserID,
			Title:   "Organizer Application Rejected",
			Message: notifMsg,
			Type:    models.NotificationTypeOrganizerRejected,
			IsRead:  false,
		})
	})
	if err != nil {
		return dto.OrganizerProfileResponse{}, err
	}

	return s.AdminGetOrganizer(ctx, organizerID)
}

func trimOptionalPtr(val *string) *string {
	if val == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*val)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
