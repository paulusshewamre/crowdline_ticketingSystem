package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/models"
)

// MaxEventImages enforces the maximum number of promotional images per event (FR-05).
const MaxEventImages int64 = 5

// UploadEventDocument validates and stores a private legal permit document for an event (FR-05, §18.2).
func (s *EventService) UploadEventDocument(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	documentType string,
	fileName string,
	reader io.Reader,
	declaredSize int64,
	ipAddress string,
) (dto.EventDocumentResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.EventDocumentResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.EventDocumentResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedDocType := strings.TrimSpace(documentType)
	if len(trimmedDocType) < 2 || len(trimmedDocType) > 100 {
		return dto.EventDocumentResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_DOCUMENT_TYPE",
			"document_type must be between 2 and 100 characters",
			map[string]string{"field": "document_type"},
		)
	}

	cleanFileName := strings.TrimSpace(filepath.Base(fileName))
	if cleanFileName == "" || cleanFileName == "." || cleanFileName == ".." || len(cleanFileName) > 255 {
		return dto.EventDocumentResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_FILE_NAME",
			"A valid file name is required",
			map[string]string{"field": "file"},
		)
	}

	ev, err := s.eventRepo.GetByIDAndOrganizerID(ctx, eventID, org.ID)
	if err != nil {
		return dto.EventDocumentResponse{}, err
	}
	if ev.Status == models.EventStatusPendingReview || ev.Status == models.EventStatusRejected {
		return dto.EventDocumentResponse{}, domain.NewError(
			domain.ErrInvalidStateTransition,
			"INVALID_STATE_TRANSITION",
			"Legal documents cannot be uploaded while event is PENDING_REVIEW or REJECTED",
			map[string]any{"current_status": ev.Status},
		)
	}

	validated, err := storage.ValidateDocumentUpload(cleanFileName, declaredSize, reader)
	if err != nil {
		return dto.EventDocumentResponse{}, err
	}

	storageKey := fmt.Sprintf("events/%s/documents/%s%s", eventID.String(), uuid.NewString(), validated.Extension)
	writtenBytes, err := s.storage.Save(ctx, storageKey, validated.Reader)
	if err != nil {
		return dto.EventDocumentResponse{}, err
	}

	doc := &models.EventDocument{
		EventID:      eventID,
		DocumentType: trimmedDocType,
		FileName:     cleanFileName,
		StorageKey:   storageKey,
		MimeType:     validated.MimeType,
		FileSize:     writtenBytes,
	}

	txErr := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}
		if locked.Status == models.EventStatusPendingReview || locked.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Legal documents cannot be uploaded while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": locked.Status},
			)
		}

		if createErr := s.docRepo.Create(txCtx, doc); createErr != nil {
			return createErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":      eventID.String(),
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
			Action:     "EVENT_DOCUMENT_UPLOADED",
			EntityType: "event_document",
			EntityID:   &doc.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if txErr != nil {
		if delErr := s.storage.Delete(context.Background(), storageKey); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"compensating storage delete failed after event document upload rollback",
				"storage_key", storageKey,
				"event_id", eventID.String(),
				"error", delErr,
			)
		}
		return dto.EventDocumentResponse{}, txErr
	}

	return dto.ToEventDocumentResponse(doc), nil
}

// DownloadEventDocument enforces strict owner-organizer or active-admin access to private legal permits (FR-05, FR-06).
func (s *EventService) DownloadEventDocument(
	ctx context.Context,
	callerUserID uuid.UUID,
	callerRole models.UserRole,
	eventID uuid.UUID,
	docID uuid.UUID,
) (dto.DocumentDownloadResult, error) {
	if callerUserID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.ErrUnauthorized
	}
	if eventID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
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

	switch callerRole {
	case models.RoleAdmin:
		if err := s.verifyActiveAdminUser(ctx, callerUserID); err != nil {
			return dto.DocumentDownloadResult{}, err
		}
		if _, err := s.eventRepo.GetByID(ctx, eventID); err != nil {
			return dto.DocumentDownloadResult{}, err
		}

	case models.RoleOrganizer:
		user, err := s.userRepo.GetByID(ctx, callerUserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return dto.DocumentDownloadResult{}, domain.ErrUnauthorized
			}
			return dto.DocumentDownloadResult{}, err
		}
		if user.Role != models.RoleOrganizer || !user.IsActive {
			return dto.DocumentDownloadResult{}, domain.ErrForbidden
		}
		profile, err := s.organizerRepo.GetByUserID(ctx, callerUserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return dto.DocumentDownloadResult{}, domain.ErrForbidden
			}
			return dto.DocumentDownloadResult{}, err
		}
		if _, err := s.eventRepo.GetByIDAndOrganizerID(ctx, eventID, profile.ID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				// Avoid leaking whether another organizer's event ID exists.
				if _, existsErr := s.eventRepo.GetByID(ctx, eventID); existsErr == nil {
					return dto.DocumentDownloadResult{}, domain.ErrForbidden
				}
			}
			return dto.DocumentDownloadResult{}, err
		}

	default:
		return dto.DocumentDownloadResult{}, domain.ErrForbidden
	}

	doc, err := s.docRepo.GetByIDAndEventID(ctx, docID, eventID)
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

// DeleteEventDocument deletes a legal permit document in DRAFT or CHANGES_REQUESTED status (FR-05).
func (s *EventService) DeleteEventDocument(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	docID uuid.UUID,
	ipAddress string,
) error {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return err
	}
	if eventID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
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

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusDraft && locked.Status != models.EventStatusChangesRequested {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Legal documents can only be deleted while an event is in DRAFT or CHANGES_REQUESTED status",
				map[string]any{"current_status": locked.Status},
			)
		}

		doc, docErr := s.docRepo.GetByIDAndEventID(txCtx, docID, eventID)
		if docErr != nil {
			return docErr
		}

		if delErr := s.docRepo.DeleteByIDAndEventID(txCtx, docID, eventID); delErr != nil {
			return delErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":      eventID.String(),
			"document_id":   doc.ID.String(),
			"document_type": doc.DocumentType,
			"file_name":     doc.FileName,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_DOCUMENT_DELETED",
			EntityType: "event_document",
			EntityID:   &doc.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		storageKeyToDelete = doc.StorageKey
		return nil
	})
	if err != nil {
		return err
	}

	if storageKeyToDelete != "" {
		if delErr := s.storage.Delete(context.Background(), storageKeyToDelete); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"post-commit storage delete failed for deleted event document",
				"storage_key", storageKeyToDelete,
				"event_id", eventID.String(),
				"document_id", docID.String(),
				"error", delErr,
			)
		}
	}

	return nil
}

// UploadEventImage validates and stores a promotional event image (JPEG/PNG/WEBP <= 5 MiB, max 5 per event).
func (s *EventService) UploadEventImage(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	fileName string,
	reader io.Reader,
	declaredSize int64,
	isPrimaryRequested bool,
	ipAddress string,
) (dto.EventImageResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.EventImageResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	cleanFileName := strings.TrimSpace(filepath.Base(fileName))
	if cleanFileName == "" || cleanFileName == "." || cleanFileName == ".." || len(cleanFileName) > 255 {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_FILE_NAME",
			"A valid image file name is required",
			map[string]string{"field": "file"},
		)
	}

	ev, err := s.eventRepo.GetByIDAndOrganizerID(ctx, eventID, org.ID)
	if err != nil {
		return dto.EventImageResponse{}, err
	}
	if ev.Status == models.EventStatusPendingReview || ev.Status == models.EventStatusRejected {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrInvalidStateTransition,
			"INVALID_STATE_TRANSITION",
			"Promotional images cannot be uploaded while event is PENDING_REVIEW or REJECTED",
			map[string]any{"current_status": ev.Status},
		)
	}

	currentCount, err := s.imgRepo.CountByEventID(ctx, eventID)
	if err != nil {
		return dto.EventImageResponse{}, err
	}
	if currentCount >= MaxEventImages {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrConflict,
			"MAX_EVENT_IMAGES_REACHED",
			fmt.Sprintf("An event can have at most %d promotional images", MaxEventImages),
			map[string]int64{"max_images": MaxEventImages},
		)
	}

	validated, err := storage.ValidateImageUpload(cleanFileName, declaredSize, reader)
	if err != nil {
		return dto.EventImageResponse{}, err
	}

	storageKey := fmt.Sprintf("events/%s/images/%s%s", eventID.String(), uuid.NewString(), validated.Extension)
	writtenBytes, err := s.storage.Save(ctx, storageKey, validated.Reader)
	if err != nil {
		return dto.EventImageResponse{}, err
	}

	img := &models.EventImage{
		EventID:    eventID,
		FileName:   cleanFileName,
		StorageKey: storageKey,
		MimeType:   validated.MimeType,
		FileSize:   writtenBytes,
		IsPrimary:  false,
	}

	txErr := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}
		if locked.Status == models.EventStatusPendingReview || locked.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Promotional images cannot be uploaded while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": locked.Status},
			)
		}

		existingCount, cntErr := s.imgRepo.CountByEventID(txCtx, eventID)
		if cntErr != nil {
			return cntErr
		}
		if existingCount >= MaxEventImages {
			return domain.NewError(
				domain.ErrConflict,
				"MAX_EVENT_IMAGES_REACHED",
				fmt.Sprintf("An event can have at most %d promotional images", MaxEventImages),
				map[string]int64{"max_images": MaxEventImages},
			)
		}

		makePrimary := existingCount == 0 || isPrimaryRequested
		if existingCount == 0 {
			img.IsPrimary = true
		}

		if createErr := s.imgRepo.Create(txCtx, img); createErr != nil {
			return createErr
		}

		if makePrimary && existingCount > 0 {
			if priErr := s.imgRepo.SetPrimary(txCtx, eventID, img.ID); priErr != nil {
				return priErr
			}
			img.IsPrimary = true
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":   eventID.String(),
			"image_id":   img.ID.String(),
			"file_name":  img.FileName,
			"mime_type":  img.MimeType,
			"file_size":  img.FileSize,
			"is_primary": img.IsPrimary,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_IMAGE_UPLOADED",
			EntityType: "event_image",
			EntityID:   &img.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if txErr != nil {
		if delErr := s.storage.Delete(context.Background(), storageKey); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"compensating storage delete failed after event image upload rollback",
				"storage_key", storageKey,
				"event_id", eventID.String(),
				"error", delErr,
			)
		}
		return dto.EventImageResponse{}, txErr
	}

	return dto.ToEventImageResponse(img), nil
}

// SetPrimaryEventImage designates an existing event image as the primary promotional cover (FR-05).
func (s *EventService) SetPrimaryEventImage(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	imageID uuid.UUID,
	ipAddress string,
) (dto.EventImageResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.EventImageResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}
	if imageID == uuid.Nil {
		return dto.EventImageResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_IMAGE_ID",
			"Image ID must be a valid UUID",
			map[string]string{"field": "imgId"},
		)
	}

	var promoted *models.EventImage

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}
		if locked.Status == models.EventStatusPendingReview || locked.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Promotional images cannot be modified while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": locked.Status},
			)
		}

		if priErr := s.imgRepo.SetPrimary(txCtx, eventID, imageID); priErr != nil {
			return priErr
		}

		updatedImg, getErr := s.imgRepo.GetByIDAndEventID(txCtx, imageID, eventID)
		if getErr != nil {
			return getErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id": eventID.String(),
			"image_id": imageID.String(),
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_PRIMARY_IMAGE_UPDATED",
			EntityType: "event_image",
			EntityID:   &imageID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		promoted = updatedImg
		return nil
	})
	if err != nil {
		return dto.EventImageResponse{}, err
	}

	return dto.ToEventImageResponse(promoted), nil
}

// DeleteEventImage deletes a promotional image, promotes a fallback primary image if needed, and removes the disk file.
func (s *EventService) DeleteEventImage(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	imageID uuid.UUID,
	ipAddress string,
) error {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return err
	}
	if eventID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}
	if imageID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_IMAGE_ID",
			"Image ID must be a valid UUID",
			map[string]string{"field": "imgId"},
		)
	}

	var storageKeyToDelete string

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}
		if locked.Status == models.EventStatusPendingReview || locked.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Promotional images cannot be deleted while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": locked.Status},
			)
		}

		img, imgErr := s.imgRepo.GetByIDAndEventID(txCtx, imageID, eventID)
		if imgErr != nil {
			return imgErr
		}

		if delErr := s.imgRepo.DeleteByIDAndEventID(txCtx, imageID, eventID); delErr != nil {
			return delErr
		}

		if img.IsPrimary {
			remaining, listErr := s.imgRepo.ListByEventID(txCtx, eventID)
			if listErr != nil {
				return listErr
			}
			if len(remaining) > 0 {
				if priErr := s.imgRepo.SetPrimary(txCtx, eventID, remaining[0].ID); priErr != nil {
					return priErr
				}
			}
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":  eventID.String(),
			"image_id":  imageID.String(),
			"file_name": img.FileName,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_IMAGE_DELETED",
			EntityType: "event_image",
			EntityID:   &imageID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		storageKeyToDelete = img.StorageKey
		return nil
	})
	if err != nil {
		return err
	}

	if storageKeyToDelete != "" {
		if delErr := s.storage.Delete(context.Background(), storageKeyToDelete); delErr != nil {
			s.logger.ErrorContext(
				context.Background(),
				"post-commit storage delete failed for deleted event image",
				"storage_key", storageKeyToDelete,
				"event_id", eventID.String(),
				"image_id", imageID.String(),
				"error", delErr,
			)
		}
	}

	return nil
}

// OpenEventImage serves APPROVED event images publicly and restricts non-APPROVED previews to the owning organizer or an active admin.
func (s *EventService) OpenEventImage(
	ctx context.Context,
	callerUserID uuid.UUID,
	callerRole models.UserRole,
	eventID uuid.UUID,
	imageID uuid.UUID,
) (dto.DocumentDownloadResult, error) {
	if eventID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}
	if imageID == uuid.Nil {
		return dto.DocumentDownloadResult{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_IMAGE_ID",
			"Image ID must be a valid UUID",
			map[string]string{"field": "imgId"},
		)
	}

	ev, err := s.eventRepo.GetByID(ctx, eventID)
	if err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	if ev.Status != models.EventStatusApproved {
		if callerUserID == uuid.Nil {
			return dto.DocumentDownloadResult{}, domain.ErrNotFound
		}

		switch callerRole {
		case models.RoleAdmin:
			if adminErr := s.verifyActiveAdminUser(ctx, callerUserID); adminErr != nil {
				return dto.DocumentDownloadResult{}, domain.ErrNotFound
			}
		case models.RoleOrganizer:
			user, userErr := s.userRepo.GetByID(ctx, callerUserID)
			if userErr != nil || user.Role != models.RoleOrganizer || !user.IsActive {
				return dto.DocumentDownloadResult{}, domain.ErrNotFound
			}
			org, orgErr := s.organizerRepo.GetByUserID(ctx, callerUserID)
			if orgErr != nil || org.ID != ev.OrganizerID {
				return dto.DocumentDownloadResult{}, domain.ErrNotFound
			}
		default:
			return dto.DocumentDownloadResult{}, domain.ErrNotFound
		}
	}

	img, err := s.imgRepo.GetByIDAndEventID(ctx, imageID, eventID)
	if err != nil {
		return dto.DocumentDownloadResult{}, err
	}

	return dto.DocumentDownloadResult{
		FileName:   img.FileName,
		MimeType:   img.MimeType,
		FileSize:   img.FileSize,
		StorageKey: img.StorageKey,
		IsPublic:   ev.Status == models.EventStatusApproved,
	}, nil
}
