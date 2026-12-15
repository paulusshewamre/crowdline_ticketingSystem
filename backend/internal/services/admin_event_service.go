package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// AdminListEvents returns paginated events with organizer context for the admin moderation queue (FR-06).
func (s *EventService) AdminListEvents(
	ctx context.Context,
	adminID uuid.UUID,
	query dto.AdminEventsQuery,
) ([]dto.AdminEventResponse, dto.Pagination, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return nil, dto.Pagination{}, err
	}

	page, limit, err := validatePageAndLimit(query.Page, query.Limit, defaultEventsPage, defaultEventsLimit, maxEventsLimit)
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	var statusPtr *models.EventStatus
	if rawStatus := strings.ToUpper(strings.TrimSpace(query.Status)); rawStatus != "" {
		st := models.EventStatus(rawStatus)
		if !st.IsValid() {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_STATUS_FILTER",
				"Status filter must be DRAFT, PENDING_REVIEW, CHANGES_REQUESTED, APPROVED, REJECTED, or SUSPENDED",
				map[string]string{"field": "status"},
			)
		}
		statusPtr = &st
	}

	var organizerIDPtr *uuid.UUID
	if rawOrgID := strings.TrimSpace(query.OrganizerID); rawOrgID != "" {
		parsed, parseErr := uuid.Parse(rawOrgID)
		if parseErr != nil || parsed == uuid.Nil {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_ORGANIZER_ID",
				"organizer_id filter must be a valid UUID",
				map[string]string{"field": "organizer_id"},
			)
		}
		organizerIDPtr = &parsed
	}

	var categoryPtr *models.EventCategory
	if rawCat := strings.ToUpper(strings.TrimSpace(query.Category)); rawCat != "" {
		cat := models.EventCategory(rawCat)
		if !cat.IsValid() {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_CATEGORY_FILTER",
				"category filter must be CONCERT, FESTIVAL, EXHIBITION, SPORTS, CONFERENCE, or OTHER",
				map[string]string{"field": "category"},
			)
		}
		categoryPtr = &cat
	}

	records, total, err := s.eventRepo.ListAdmin(ctx, repositories.AdminEventListFilter{
		Status:      statusPtr,
		OrganizerID: organizerIDPtr,
		Category:    categoryPtr,
		Query:       strings.TrimSpace(query.Query),
		Page:        page,
		Limit:       limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	items := make([]dto.AdminEventResponse, 0, len(records))
	for i := range records {
		rec := &records[i]
		items = append(items, buildAdminEventResponse(rec, nil, nil, nil))
	}

	return items, buildPagination(page, limit, total), nil
}

// AdminGetEvent retrieves full event metadata, organizer summary, ticket categories, images, and legal documents (FR-06).
func (s *EventService) AdminGetEvent(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	rec, err := s.eventRepo.GetAdminDetailByID(ctx, eventID)
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	cats, err := s.catRepo.ListByEventID(ctx, eventID, true)
	if err != nil {
		return dto.AdminEventResponse{}, err
	}
	imgs, err := s.imgRepo.ListByEventID(ctx, eventID)
	if err != nil {
		return dto.AdminEventResponse{}, err
	}
	docs, err := s.docRepo.ListByEventID(ctx, eventID)
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return buildAdminEventResponse(rec, cats, imgs, docs), nil
}

// AdminApproveEvent transitions a PENDING_REVIEW event to APPROVED, sets published_at, logs audit entry, and notifies organizer.
func (s *EventService) AdminApproveEvent(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
	comments *string,
	ipAddress string,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedComments := trimOptionalPtr(comments)

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusPendingReview {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only PENDING_REVIEW events can be approved",
				map[string]any{"current_status": locked.Status},
			)
		}

		activeCatCount, catErr := s.catRepo.CountActiveByEventID(txCtx, eventID)
		if catErr != nil {
			return catErr
		}
		docCount, docErr := s.docRepo.CountByEventID(txCtx, eventID)
		if docErr != nil {
			return docErr
		}
		if activeCatCount < 1 || docCount < 1 {
			return domain.NewError(
				domain.ErrSemanticRule,
				"EVENT_SUBMISSION_INCOMPLETE",
				"Event must have at least one active ticket category and one legal document before approval",
				map[string]any{
					"active_ticket_categories": activeCatCount,
					"legal_documents":          docCount,
				},
			)
		}

		org, orgErr := s.organizerRepo.GetByID(txCtx, locked.OrganizerID)
		if orgErr != nil {
			return orgErr
		}

		now := s.now().UTC()
		if _, updErr := s.eventRepo.UpdateReviewDecision(
			txCtx,
			eventID,
			models.EventStatusApproved,
			trimmedComments,
			adminID,
			now,
			&now,
		); updErr != nil {
			return updErr
		}

		auditPayload := map[string]any{
			"event_id":        eventID.String(),
			"organizer_id":    locked.OrganizerID.String(),
			"event_name":      locked.Name,
			"previous_status": models.EventStatusPendingReview,
			"status":          models.EventStatusApproved,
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
			Action:     "EVENT_APPROVED",
			EntityType: "event",
			EntityID:   &eventID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		notifMsg := fmt.Sprintf("Your event \"%s\" has been approved and is now visible to the public.", locked.Name)
		if trimmedComments != nil {
			notifMsg = fmt.Sprintf("%s Reviewer notes: %s", notifMsg, *trimmedComments)
		}

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID:  org.UserID,
			Title:   "Event Approved",
			Message: notifMsg,
			Type:    models.NotificationTypeEventApproved,
			IsRead:  false,
		})
	})
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return s.AdminGetEvent(ctx, adminID, eventID)
}

// AdminRequestEventChanges transitions a PENDING_REVIEW event to CHANGES_REQUESTED with mandatory reviewer feedback.
func (s *EventService) AdminRequestEventChanges(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
	comments string,
	ipAddress string,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedComments := strings.TrimSpace(comments)
	if len(trimmedComments) < 3 || len(trimmedComments) > 1000 {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_REVIEW_COMMENTS",
			"Review comments must be between 3 and 1000 characters",
			map[string]string{"field": "comments"},
		)
	}

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusPendingReview {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Changes can only be requested for PENDING_REVIEW events",
				map[string]any{"current_status": locked.Status},
			)
		}

		org, orgErr := s.organizerRepo.GetByID(txCtx, locked.OrganizerID)
		if orgErr != nil {
			return orgErr
		}

		now := s.now().UTC()
		if _, updErr := s.eventRepo.UpdateReviewDecision(
			txCtx,
			eventID,
			models.EventStatusChangesRequested,
			&trimmedComments,
			adminID,
			now,
			nil,
		); updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":        eventID.String(),
			"organizer_id":    locked.OrganizerID.String(),
			"event_name":      locked.Name,
			"previous_status": models.EventStatusPendingReview,
			"status":          models.EventStatusChangesRequested,
			"review_comments": trimmedComments,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &adminID,
			Action:     "EVENT_CHANGES_REQUESTED",
			EntityType: "event",
			EntityID:   &eventID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID: org.UserID,
			Title:  "Event Changes Requested",
			Message: fmt.Sprintf(
				"Administrators requested updates to \"%s\": %s. Please update your event and resubmit for review.",
				locked.Name,
				trimmedComments,
			),
			Type:   models.NotificationTypeEventChangesRequired,
			IsRead: false,
		})
	})
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return s.AdminGetEvent(ctx, adminID, eventID)
}

// AdminRejectEvent transitions a PENDING_REVIEW event to terminal REJECTED status with a mandatory reason.
func (s *EventService) AdminRejectEvent(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
	reason string,
	ipAddress string,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedReason := strings.TrimSpace(reason)
	if len(trimmedReason) < 3 || len(trimmedReason) > 1000 {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_REJECTION_REASON",
			"Rejection reason must be between 3 and 1000 characters",
			map[string]string{"field": "reason"},
		)
	}

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusPendingReview {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only PENDING_REVIEW events can be rejected",
				map[string]any{"current_status": locked.Status},
			)
		}

		org, orgErr := s.organizerRepo.GetByID(txCtx, locked.OrganizerID)
		if orgErr != nil {
			return orgErr
		}

		now := s.now().UTC()
		if _, updErr := s.eventRepo.UpdateReviewDecision(
			txCtx,
			eventID,
			models.EventStatusRejected,
			&trimmedReason,
			adminID,
			now,
			nil,
		); updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":        eventID.String(),
			"organizer_id":    locked.OrganizerID.String(),
			"event_name":      locked.Name,
			"previous_status": models.EventStatusPendingReview,
			"status":          models.EventStatusRejected,
			"reason":          trimmedReason,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &adminID,
			Action:     "EVENT_REJECTED",
			EntityType: "event",
			EntityID:   &eventID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID: org.UserID,
			Title:  "Event Rejected",
			Message: fmt.Sprintf(
				"Your event submission \"%s\" was rejected. Reason: %s.",
				locked.Name,
				trimmedReason,
			),
			Type:   models.NotificationTypeEventRejected,
			IsRead: false,
		})
	})
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return s.AdminGetEvent(ctx, adminID, eventID)
}

// AdminSuspendEvent suspends an APPROVED event, cascades cancellation/suspension across holds/orders/tickets, and notifies stakeholders.
func (s *EventService) AdminSuspendEvent(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
	reason string,
	ipAddress string,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedReason := strings.TrimSpace(reason)
	if len(trimmedReason) < 3 || len(trimmedReason) > 1000 {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_SUSPENSION_REASON",
			"Suspension reason must be between 3 and 1000 characters",
			map[string]string{"field": "reason"},
		)
	}

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusApproved {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only APPROVED events can be suspended",
				map[string]any{"current_status": locked.Status},
			)
		}

		org, orgErr := s.organizerRepo.GetByID(txCtx, locked.OrganizerID)
		if orgErr != nil {
			return orgErr
		}

		now := s.now().UTC()
		cascadeRes, suspErr := s.eventRepo.SuspendCascade(txCtx, eventID, adminID, now, trimmedReason)
		if suspErr != nil {
			return suspErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":               eventID.String(),
			"organizer_id":           locked.OrganizerID.String(),
			"event_name":             locked.Name,
			"previous_status":        models.EventStatusApproved,
			"status":                 models.EventStatusSuspended,
			"suspension_reason":      trimmedReason,
			"cancelled_reservations": cascadeRes.CancelledReservations,
			"cancelled_orders":       cascadeRes.CancelledOrders,
			"suspended_tickets":      cascadeRes.SuspendedTickets,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &adminID,
			Action:     "EVENT_SUSPENDED",
			EntityType: "event",
			EntityID:   &eventID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		if notifErr := s.notifRepo.Create(txCtx, &models.Notification{
			UserID: org.UserID,
			Title:  "Event Suspended",
			Message: fmt.Sprintf(
				"Your event \"%s\" has been suspended by an administrator. Reason: %s.",
				locked.Name,
				trimmedReason,
			),
			Type:   models.NotificationTypeEventSuspended,
			IsRead: false,
		}); notifErr != nil {
			return notifErr
		}

		for _, customerID := range cascadeRes.AffectedCustomerIDs {
			if custNotifErr := s.notifRepo.Create(txCtx, &models.Notification{
				UserID: customerID,
				Title:  "Event Temporarily Suspended",
				Message: fmt.Sprintf(
					"The event \"%s\" has been suspended by platform administrators (%s). Active holds and pending checkouts were cancelled, and existing tickets are temporarily suspended.",
					locked.Name,
					trimmedReason,
				),
				Type:   models.NotificationTypeEventSuspended,
				IsRead: false,
			}); custNotifErr != nil {
				return custNotifErr
			}
		}

		return nil
	})
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return s.AdminGetEvent(ctx, adminID, eventID)
}

// AdminUnsuspendEvent reinstates a SUSPENDED event to APPROVED and restores SUSPENDED tickets on CONFIRMED orders.
func (s *EventService) AdminUnsuspendEvent(
	ctx context.Context,
	adminID uuid.UUID,
	eventID uuid.UUID,
	comments *string,
	ipAddress string,
) (dto.AdminEventResponse, error) {
	if err := s.verifyActiveAdminUser(ctx, adminID); err != nil {
		return dto.AdminEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.AdminEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	trimmedComments := trimOptionalPtr(comments)

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusSuspended {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only SUSPENDED events can be reinstated",
				map[string]any{"current_status": locked.Status},
			)
		}

		org, orgErr := s.organizerRepo.GetByID(txCtx, locked.OrganizerID)
		if orgErr != nil {
			return orgErr
		}

		now := s.now().UTC()
		unsuspRes, unsuspErr := s.eventRepo.UnsuspendCascade(txCtx, eventID, adminID, now, trimmedComments)
		if unsuspErr != nil {
			return unsuspErr
		}

		auditPayload := map[string]any{
			"event_id":         eventID.String(),
			"organizer_id":     locked.OrganizerID.String(),
			"event_name":       locked.Name,
			"previous_status":  models.EventStatusSuspended,
			"status":           models.EventStatusApproved,
			"restored_tickets": unsuspRes.RestoredTickets,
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
			Action:     "EVENT_UNSUSPENDED",
			EntityType: "event",
			EntityID:   &eventID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		}); auditErr != nil {
			return auditErr
		}

		msg := fmt.Sprintf("Your event \"%s\" has been reinstated and is once again live for ticket sales.", locked.Name)
		if trimmedComments != nil {
			msg = fmt.Sprintf("%s Reviewer notes: %s", msg, *trimmedComments)
		}

		return s.notifRepo.Create(txCtx, &models.Notification{
			UserID:  org.UserID,
			Title:   "Event Reinstated",
			Message: msg,
			Type:    models.NotificationTypeEventUnsuspended,
			IsRead:  false,
		})
	})
	if err != nil {
		return dto.AdminEventResponse{}, err
	}

	return s.AdminGetEvent(ctx, adminID, eventID)
}

func buildAdminEventResponse(
	rec *repositories.AdminEventListRecord,
	cats []models.TicketCategory,
	imgs []models.EventImage,
	docs []models.EventDocument,
) dto.AdminEventResponse {
	orgResp := buildOrganizerEventResponse(&rec.Event, cats, imgs, docs)
	if len(cats) == 0 {
		orgResp.AllocatedQuantity = rec.AllocatedQuantity
		orgResp.HasSalesOrHolds = rec.HasSalesOrHolds
	}

	var orgSummary *dto.EventOrganizerDetailSummary
	if rec.Event.OrganizerID != uuid.Nil {
		orgSummary = &dto.EventOrganizerDetailSummary{
			ID:               rec.Event.OrganizerID,
			UserID:           rec.OrganizerUserID,
			OrganizationName: rec.OrganizerName,
			ApprovalStatus:   rec.OrganizerApprovalStatus,
			ContactEmail:     rec.OrganizerContactEmail,
		}
	}

	return dto.AdminEventResponse{
		OrganizerEventResponse: orgResp,
		ReviewedBy:             rec.Event.ReviewedBy,
		SuspendedBy:            rec.Event.SuspendedBy,
		Organizer:              orgSummary,
	}
}
