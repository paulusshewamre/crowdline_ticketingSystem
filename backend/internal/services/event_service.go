package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	defaultEventsPage  = 1
	defaultEventsLimit = 20
	maxEventsLimit     = 100
)

// EventService implements Phase 5 event management, ticket category inventory,
// event media/permits, admin moderation, and public discovery (FR-05, FR-06, FR-07, FR-08).
type EventService struct {
	txManager       repositories.TransactionManager
	userRepo        repositories.UserRepository
	organizerRepo   repositories.OrganizerRepository
	eventRepo       repositories.EventRepository
	docRepo         repositories.EventDocumentRepository
	imgRepo         repositories.EventImageRepository
	catRepo         repositories.TicketCategoryRepository
	notifRepo       repositories.NotificationRepository
	auditRepo       repositories.AuditLogRepository
	storage         storage.StorageService
	defaultCurrency string
	logger          *slog.Logger
	now             func() time.Time
}

// NewEventService constructs an EventService after validating all required dependencies.
func NewEventService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	organizerRepo repositories.OrganizerRepository,
	eventRepo repositories.EventRepository,
	docRepo repositories.EventDocumentRepository,
	imgRepo repositories.EventImageRepository,
	catRepo repositories.TicketCategoryRepository,
	notifRepo repositories.NotificationRepository,
	auditRepo repositories.AuditLogRepository,
	storageSvc storage.StorageService,
	defaultCurrency string,
) (*EventService, error) {
	if txManager == nil {
		return nil, fmt.Errorf("txManager cannot be nil")
	}
	if userRepo == nil {
		return nil, fmt.Errorf("userRepo cannot be nil")
	}
	if organizerRepo == nil {
		return nil, fmt.Errorf("organizerRepo cannot be nil")
	}
	if eventRepo == nil {
		return nil, fmt.Errorf("eventRepo cannot be nil")
	}
	if docRepo == nil {
		return nil, fmt.Errorf("docRepo cannot be nil")
	}
	if imgRepo == nil {
		return nil, fmt.Errorf("imgRepo cannot be nil")
	}
	if catRepo == nil {
		return nil, fmt.Errorf("catRepo cannot be nil")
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

	currency := strings.ToUpper(strings.TrimSpace(defaultCurrency))
	if currency == "" {
		currency = "ETB"
	}
	if len(currency) != 3 {
		return nil, fmt.Errorf("defaultCurrency must be a 3-letter ISO code, got %q", defaultCurrency)
	}

	return &EventService{
		txManager:       txManager,
		userRepo:        userRepo,
		organizerRepo:   organizerRepo,
		eventRepo:       eventRepo,
		docRepo:         docRepo,
		imgRepo:         imgRepo,
		catRepo:         catRepo,
		notifRepo:       notifRepo,
		auditRepo:       auditRepo,
		storage:         storageSvc,
		defaultCurrency: currency,
		logger:          slog.Default(),
		now:             time.Now,
	}, nil
}

// SetLogger overrides the structured logger used for operational and storage-reconciliation errors.
func (s *EventService) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

func (s *EventService) resolveApprovedOrganizer(ctx context.Context, userID uuid.UUID) (*models.OrganizerProfile, error) {
	if userID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, err
	}

	if user.Role != models.RoleOrganizer {
		return nil, domain.NewError(
			domain.ErrForbidden,
			"FORBIDDEN",
			"Organizer role is required for this action",
			nil,
		)
	}
	if !user.IsActive {
		return nil, domain.NewError(
			domain.ErrForbidden,
			"ACCOUNT_DEACTIVATED",
			"Organizer account is deactivated",
			nil,
		)
	}

	profile, err := s.organizerRepo.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(
				domain.ErrForbidden,
				"ORGANIZER_NOT_APPROVED",
				"You must complete and receive approval for your organizer profile before managing events",
				map[string]any{"approval_status": nil},
			)
		}
		return nil, err
	}

	if profile.ApprovalStatus != models.ApprovalStatusApproved {
		return nil, domain.NewError(
			domain.ErrForbidden,
			"ORGANIZER_NOT_APPROVED",
			"Your organizer profile must be approved before creating or managing events",
			map[string]any{"approval_status": profile.ApprovalStatus},
		)
	}

	return profile, nil
}

func (s *EventService) verifyActiveAdminUser(ctx context.Context, adminID uuid.UUID) error {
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

// CreateEvent creates a new event in DRAFT status for an APPROVED organizer (FR-05, BR-01).
func (s *EventService) CreateEvent(
	ctx context.Context,
	userID uuid.UUID,
	req dto.CreateEventRequest,
	ipAddress string,
) (dto.OrganizerEventResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	name := strings.TrimSpace(req.Name)
	if len(name) < 2 || len(name) > 200 {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_NAME",
			"Event name must be between 2 and 200 characters",
			map[string]string{"field": "name"},
		)
	}

	category := models.EventCategory(strings.ToUpper(strings.TrimSpace(string(req.Category))))
	if !category.IsValid() {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_CATEGORY",
			"Category must be CONCERT, FESTIVAL, EXHIBITION, SPORTS, CONFERENCE, or OTHER",
			map[string]string{"field": "category"},
		)
	}

	description := strings.TrimSpace(req.Description)
	if len(description) < 10 || len(description) > 10000 {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_DESCRIPTION",
			"Description must be between 10 and 10000 characters",
			map[string]string{"field": "description"},
		)
	}

	location := strings.TrimSpace(req.Location)
	if len(location) < 2 || len(location) > 500 {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_LOCATION",
			"Location must be between 2 and 500 characters",
			map[string]string{"field": "location"},
		)
	}

	if req.Capacity < 1 || req.Capacity > 1000000 {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_CAPACITY",
			"Capacity must be between 1 and 1,000,000",
			map[string]string{"field": "capacity"},
		)
	}

	if req.StartDate.IsZero() {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_START_DATE",
			"Start date is required",
			map[string]string{"field": "start_date"},
		)
	}

	startDate := req.StartDate.UTC()
	var endDate *time.Time
	if req.EndDate != nil {
		if req.EndDate.IsZero() {
			return dto.OrganizerEventResponse{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_END_DATE",
				"End date must be a valid timestamp",
				map[string]string{"field": "end_date"},
			)
		}
		ed := req.EndDate.UTC()
		if ed.Before(startDate) {
			return dto.OrganizerEventResponse{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_DATE_RANGE",
				"End date must be on or after start date",
				map[string]string{"field": "end_date"},
			)
		}
		endDate = &ed
	}

	event := &models.Event{
		OrganizerID: org.ID,
		Name:        name,
		Category:    category,
		Description: description,
		StartDate:   startDate,
		EndDate:     endDate,
		Location:    location,
		Capacity:    req.Capacity,
		Status:      models.EventStatusDraft,
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		if createErr := s.eventRepo.Create(txCtx, event); createErr != nil {
			return createErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":     event.ID.String(),
			"organizer_id": org.ID.String(),
			"name":         event.Name,
			"category":     event.Category,
			"capacity":     event.Capacity,
			"status":       event.Status,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_CREATED",
			EntityType: "event",
			EntityID:   &event.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	return buildOrganizerEventResponse(event, nil, nil, nil), nil
}

// ListOrganizerEvents returns paginated events owned by the approved organizer (FR-05).
func (s *EventService) ListOrganizerEvents(
	ctx context.Context,
	userID uuid.UUID,
	query dto.OrganizerEventsQuery,
) ([]dto.OrganizerEventResponse, dto.Pagination, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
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

	records, total, err := s.eventRepo.ListByOrganizerID(ctx, org.ID, repositories.OrganizerEventListFilter{
		Status: statusPtr,
		Query:  strings.TrimSpace(query.Query),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	items := make([]dto.OrganizerEventResponse, 0, len(records))
	for i := range records {
		rec := &records[i]
		resp := buildOrganizerEventResponse(&rec.Event, nil, nil, nil)
		resp.AllocatedQuantity = rec.AllocatedQuantity
		resp.HasSalesOrHolds = rec.HasSalesOrHolds
		items = append(items, resp)
	}

	return items, buildPagination(page, limit, total), nil
}

// GetOrganizerEvent retrieves full details, ticket categories, images, and legal documents for an organizer's event.
func (s *EventService) GetOrganizerEvent(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
) (dto.OrganizerEventResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	event, err := s.eventRepo.GetByIDAndOrganizerID(ctx, eventID, org.ID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	cats, err := s.catRepo.ListByEventID(ctx, eventID, true)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}
	imgs, err := s.imgRepo.ListByEventID(ctx, eventID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}
	docs, err := s.docRepo.ListByEventID(ctx, eventID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	return buildOrganizerEventResponse(event, cats, imgs, docs), nil
}

// UpdateEvent updates event metadata while enforcing edit locks and post-sales DEC-19 restrictions (FR-05, DEC-19).
func (s *EventService) UpdateEvent(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	req dto.UpdateEventRequest,
	ipAddress string,
) (dto.OrganizerEventResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status == models.EventStatusPendingReview || locked.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Events cannot be edited while PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": locked.Status},
			)
		}

		cats, catErr := s.catRepo.ListByEventID(txCtx, eventID, true)
		if catErr != nil {
			return catErr
		}
		allocatedQty, hasSalesOrHolds := summarizeCategories(cats)

		if (locked.Status == models.EventStatusApproved || locked.Status == models.EventStatusSuspended) && hasSalesOrHolds {
			if req.Name != nil ||
				req.Category != nil ||
				req.StartDate != nil ||
				req.EndDate != nil ||
				req.ClearEndDate ||
				req.Location != nil ||
				req.Capacity != nil {
				return domain.NewError(
					domain.ErrConflict,
					"EVENT_CORE_FIELDS_LOCKED",
					"Core event details (name, category, dates, location, capacity) are locked after tickets have been sold or reserved",
					map[string]any{"current_status": locked.Status},
				)
			}
		}

		if req.Name != nil {
			trimmed := strings.TrimSpace(*req.Name)
			if len(trimmed) < 2 || len(trimmed) > 200 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_EVENT_NAME",
					"Event name must be between 2 and 200 characters",
					map[string]string{"field": "name"},
				)
			}
			locked.Name = trimmed
		}

		if req.Category != nil {
			cat := models.EventCategory(strings.ToUpper(strings.TrimSpace(string(*req.Category))))
			if !cat.IsValid() {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_EVENT_CATEGORY",
					"Category must be CONCERT, FESTIVAL, EXHIBITION, SPORTS, CONFERENCE, or OTHER",
					map[string]string{"field": "category"},
				)
			}
			locked.Category = cat
		}

		if req.Description != nil {
			trimmed := strings.TrimSpace(*req.Description)
			if len(trimmed) < 10 || len(trimmed) > 10000 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_EVENT_DESCRIPTION",
					"Description must be between 10 and 10000 characters",
					map[string]string{"field": "description"},
				)
			}
			locked.Description = trimmed
		}

		if req.StartDate != nil {
			if req.StartDate.IsZero() {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_START_DATE",
					"Start date must be a valid timestamp",
					map[string]string{"field": "start_date"},
				)
			}
			locked.StartDate = req.StartDate.UTC()
		}

		if req.ClearEndDate {
			locked.EndDate = nil
		} else if req.EndDate != nil {
			if req.EndDate.IsZero() {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_END_DATE",
					"End date must be a valid timestamp",
					map[string]string{"field": "end_date"},
				)
			}
			ed := req.EndDate.UTC()
			locked.EndDate = &ed
		}

		if locked.EndDate != nil && locked.EndDate.Before(locked.StartDate) {
			return domain.NewError(
				domain.ErrValidation,
				"INVALID_DATE_RANGE",
				"End date must be on or after start date",
				map[string]string{"field": "end_date"},
			)
		}

		if req.Location != nil {
			trimmed := strings.TrimSpace(*req.Location)
			if len(trimmed) < 2 || len(trimmed) > 500 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_EVENT_LOCATION",
					"Location must be between 2 and 500 characters",
					map[string]string{"field": "location"},
				)
			}
			locked.Location = trimmed
		}

		if req.Capacity != nil {
			newCap := *req.Capacity
			if newCap < 1 || newCap > 1000000 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_EVENT_CAPACITY",
					"Capacity must be between 1 and 1,000,000",
					map[string]string{"field": "capacity"},
				)
			}
			if newCap < allocatedQty {
				return domain.NewError(
					domain.ErrConflict,
					"CAPACITY_EXCEEDED",
					"Event capacity cannot be reduced below total allocated ticket category quantity",
					map[string]any{
						"requested_capacity": newCap,
						"allocated_quantity": allocatedQty,
					},
				)
			}
			locked.Capacity = newCap
		}

		if _, updErr := s.eventRepo.Update(txCtx, locked); updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":     locked.ID.String(),
			"organizer_id": org.ID.String(),
			"status":       locked.Status,
			"capacity":     locked.Capacity,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_UPDATED",
			EntityType: "event",
			EntityID:   &locked.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	return s.GetOrganizerEvent(ctx, userID, eventID)
}

// SubmitEventForReview validates readiness (>= 1 active ticket category and >= 1 legal document)
// and transitions a DRAFT or CHANGES_REQUESTED event into PENDING_REVIEW (FR-05).
func (s *EventService) SubmitEventForReview(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	ipAddress string,
) (dto.OrganizerEventResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.OrganizerEventResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if locked.Status != models.EventStatusDraft && locked.Status != models.EventStatusChangesRequested {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Only DRAFT or CHANGES_REQUESTED events can be submitted for review",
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
				"Events require at least one active ticket category and at least one legal permit document before submission",
				map[string]any{
					"active_ticket_categories": activeCatCount,
					"legal_documents":          docCount,
				},
			)
		}

		previousStatus := locked.Status
		locked.Status = models.EventStatusPendingReview
		locked.ReviewComments = nil

		if _, updErr := s.eventRepo.Update(txCtx, locked); updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":        locked.ID.String(),
			"organizer_id":    org.ID.String(),
			"previous_status": previousStatus,
			"status":          locked.Status,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "EVENT_SUBMITTED",
			EntityType: "event",
			EntityID:   &locked.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.OrganizerEventResponse{}, err
	}

	return s.GetOrganizerEvent(ctx, userID, eventID)
}

// CreateTicketCategory adds a ticket tier under parent event row lock and enforces BR-03 capacity bounds (FR-08, BR-03).
func (s *EventService) CreateTicketCategory(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	req dto.CreateTicketCategoryRequest,
	ipAddress string,
) (dto.TicketCategoryResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.TicketCategoryResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	name := strings.TrimSpace(req.Name)
	if len(name) < 1 || len(name) > 100 {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_NAME",
			"Ticket category name must be between 1 and 100 characters",
			map[string]string{"field": "name"},
		)
	}

	description := strings.TrimSpace(req.Description)
	if len(description) < 2 || len(description) > 2000 {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_DESCRIPTION",
			"Ticket category description must be between 2 and 2000 characters",
			map[string]string{"field": "description"},
		)
	}

	if req.Price == nil || req.Price.Cents < 0 {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_PRICE",
			"Ticket price is required and cannot be negative",
			map[string]string{"field": "price"},
		)
	}

	if req.TotalQuantity < 1 || req.TotalQuantity > 1000000 {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_QUANTITY",
			"Total quantity must be between 1 and 1,000,000",
			map[string]string{"field": "total_quantity"},
		)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	category := &models.TicketCategory{
		EventID:       eventID,
		Name:          name,
		Description:   description,
		Price:         req.Price.String(),
		Currency:      s.defaultCurrency,
		TotalQuantity: req.TotalQuantity,
		IsActive:      isActive,
	}

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		lockedEvent, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if lockedEvent.Status == models.EventStatusPendingReview || lockedEvent.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Ticket categories cannot be modified while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": lockedEvent.Status},
			)
		}

		allocatedQty, sumErr := s.catRepo.SumAllocatedByEventID(txCtx, eventID)
		if sumErr != nil {
			return sumErr
		}

		if allocatedQty+int64(req.TotalQuantity) > int64(lockedEvent.Capacity) {
			return domain.NewError(
				domain.ErrConflict,
				"CAPACITY_EXCEEDED",
				"Total allocated tickets across categories cannot exceed event capacity",
				map[string]any{
					"event_capacity":     lockedEvent.Capacity,
					"allocated_quantity": allocatedQty,
					"requested_quantity": req.TotalQuantity,
				},
			)
		}

		if createErr := s.catRepo.Create(txCtx, category); createErr != nil {
			return createErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":       eventID.String(),
			"category_id":    category.ID.String(),
			"name":           category.Name,
			"price":          category.Price,
			"currency":       category.Currency,
			"total_quantity": category.TotalQuantity,
			"is_active":      category.IsActive,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "TICKET_CATEGORY_CREATED",
			EntityType: "ticket_category",
			EntityID:   &category.ID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
	if err != nil {
		return dto.TicketCategoryResponse{}, err
	}

	return dto.ToTicketCategoryResponse(category), nil
}

// UpdateTicketCategory updates a ticket tier under parent event row lock, enforcing BR-03, DEC-19, and DEC-31.
func (s *EventService) UpdateTicketCategory(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	categoryID uuid.UUID,
	req dto.UpdateTicketCategoryRequest,
	ipAddress string,
) (dto.TicketCategoryResponse, error) {
	org, err := s.resolveApprovedOrganizer(ctx, userID)
	if err != nil {
		return dto.TicketCategoryResponse{}, err
	}
	if eventID == uuid.Nil {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}
	if categoryID == uuid.Nil {
		return dto.TicketCategoryResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_ID",
			"Ticket category ID must be a valid UUID",
			map[string]string{"field": "catId"},
		)
	}

	var updated *models.TicketCategory

	err = s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		lockedEvent, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if lockedEvent.Status == models.EventStatusPendingReview || lockedEvent.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Ticket categories cannot be modified while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": lockedEvent.Status},
			)
		}

		lockedCat, catErr := s.catRepo.GetByIDAndEventIDForUpdate(txCtx, categoryID, eventID)
		if catErr != nil {
			return catErr
		}

		committedCount := lockedCat.SoldQuantity + lockedCat.ReservedQuantity

		if req.Price != nil {
			if req.Price.Cents < 0 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_CATEGORY_PRICE",
					"Ticket price cannot be negative",
					map[string]string{"field": "price"},
				)
			}
			newPriceStr := req.Price.String()
			if (lockedEvent.Status == models.EventStatusApproved || lockedEvent.Status == models.EventStatusSuspended) &&
				committedCount > 0 &&
				newPriceStr != dto.FormatCanonicalMoney(lockedCat.Price) {
				return domain.NewError(
					domain.ErrConflict,
					"TICKET_PRICE_LOCKED",
					"Ticket category price cannot be changed after tickets have been sold or reserved on an approved event",
					map[string]any{"category_id": categoryID.String()},
				)
			}
			lockedCat.Price = newPriceStr
		}

		if req.Name != nil {
			trimmed := strings.TrimSpace(*req.Name)
			if len(trimmed) < 1 || len(trimmed) > 100 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_CATEGORY_NAME",
					"Ticket category name must be between 1 and 100 characters",
					map[string]string{"field": "name"},
				)
			}
			lockedCat.Name = trimmed
		}

		if req.Description != nil {
			trimmed := strings.TrimSpace(*req.Description)
			if len(trimmed) < 2 || len(trimmed) > 2000 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_CATEGORY_DESCRIPTION",
					"Ticket category description must be between 2 and 2000 characters",
					map[string]string{"field": "description"},
				)
			}
			lockedCat.Description = trimmed
		}

		previousQty := lockedCat.TotalQuantity
		if req.TotalQuantity != nil {
			newQty := *req.TotalQuantity
			if newQty < 0 || newQty > 1000000 {
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_CATEGORY_QUANTITY",
					"Total quantity must be between 0 and 1,000,000",
					map[string]string{"field": "total_quantity"},
				)
			}
			if newQty < committedCount {
				return domain.NewError(
					domain.ErrConflict,
					"INSUFFICIENT_INVENTORY",
					"Total ticket quantity cannot be less than already sold and reserved tickets",
					map[string]any{
						"sold_quantity":     lockedCat.SoldQuantity,
						"reserved_quantity": lockedCat.ReservedQuantity,
						"requested":         newQty,
					},
				)
			}

			allocatedQty, sumErr := s.catRepo.SumAllocatedByEventID(txCtx, eventID)
			if sumErr != nil {
				return sumErr
			}
			projectedTotal := allocatedQty - int64(previousQty) + int64(newQty)
			if projectedTotal > int64(lockedEvent.Capacity) {
				return domain.NewError(
					domain.ErrConflict,
					"CAPACITY_EXCEEDED",
					"Total allocated tickets across categories cannot exceed event capacity",
					map[string]any{
						"event_capacity":     lockedEvent.Capacity,
						"projected_quantity": projectedTotal,
					},
				)
			}
			lockedCat.TotalQuantity = newQty
		}

		if req.IsActive != nil {
			lockedCat.IsActive = *req.IsActive
		}

		if lockedCat.IsActive && lockedCat.TotalQuantity <= 0 {
			return domain.NewError(
				domain.ErrSemanticRule,
				"ACTIVE_CATEGORY_REQUIRES_POSITIVE_QUANTITY",
				"Active ticket categories must have a total quantity of at least 1",
				map[string]string{"field": "total_quantity"},
			)
		}

		saved, updErr := s.catRepo.Update(txCtx, lockedCat)
		if updErr != nil {
			return updErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":       eventID.String(),
			"category_id":    saved.ID.String(),
			"name":           saved.Name,
			"price":          saved.Price,
			"total_quantity": saved.TotalQuantity,
			"is_active":      saved.IsActive,
		})
		if marshalErr != nil {
			return marshalErr
		}

		if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "TICKET_CATEGORY_UPDATED",
			EntityType: "ticket_category",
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
		return dto.TicketCategoryResponse{}, err
	}

	return dto.ToTicketCategoryResponse(updated), nil
}

// DeleteTicketCategory hard-deletes an unused ticket category or returns 409 directing soft-deactivation (DEC-31).
func (s *EventService) DeleteTicketCategory(
	ctx context.Context,
	userID uuid.UUID,
	eventID uuid.UUID,
	categoryID uuid.UUID,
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
	if categoryID == uuid.Nil {
		return domain.NewError(
			domain.ErrValidation,
			"INVALID_CATEGORY_ID",
			"Ticket category ID must be a valid UUID",
			map[string]string{"field": "catId"},
		)
	}

	return s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		lockedEvent, lockErr := s.eventRepo.GetByIDAndOrganizerIDForUpdate(txCtx, eventID, org.ID)
		if lockErr != nil {
			return lockErr
		}

		if lockedEvent.Status == models.EventStatusPendingReview || lockedEvent.Status == models.EventStatusRejected {
			return domain.NewError(
				domain.ErrInvalidStateTransition,
				"INVALID_STATE_TRANSITION",
				"Ticket categories cannot be deleted while event is PENDING_REVIEW or REJECTED",
				map[string]any{"current_status": lockedEvent.Status},
			)
		}

		lockedCat, catErr := s.catRepo.GetByIDAndEventIDForUpdate(txCtx, categoryID, eventID)
		if catErr != nil {
			return catErr
		}

		hasRefs, refErr := s.catRepo.HasHistoricalReferences(txCtx, categoryID)
		if refErr != nil {
			return refErr
		}

		if (lockedCat.SoldQuantity+lockedCat.ReservedQuantity) > 0 || hasRefs {
			return domain.NewError(
				domain.ErrConflict,
				"CATEGORY_IN_USE",
				"Ticket category has historical reservations or orders and cannot be deleted; deactivate it by setting is_active=false",
				map[string]any{
					"category_id":       categoryID.String(),
					"sold_quantity":     lockedCat.SoldQuantity,
					"reserved_quantity": lockedCat.ReservedQuantity,
				},
			)
		}

		if delErr := s.catRepo.DeleteByIDAndEventID(txCtx, categoryID, eventID); delErr != nil {
			return delErr
		}

		details, marshalErr := json.Marshal(map[string]any{
			"event_id":    eventID.String(),
			"category_id": categoryID.String(),
			"name":        lockedCat.Name,
		})
		if marshalErr != nil {
			return marshalErr
		}

		return s.auditRepo.Create(txCtx, &models.AuditLog{
			UserID:     &userID,
			Action:     "TICKET_CATEGORY_DELETED",
			EntityType: "ticket_category",
			EntityID:   &categoryID,
			Details:    details,
			IPAddress:  normalizeIP(ipAddress),
		})
	})
}

func summarizeCategories(cats []models.TicketCategory) (allocatedQty int, hasSalesOrHolds bool) {
	for i := range cats {
		allocatedQty += cats[i].TotalQuantity
		if cats[i].SoldQuantity+cats[i].ReservedQuantity > 0 {
			hasSalesOrHolds = true
		}
	}
	return allocatedQty, hasSalesOrHolds
}

func buildOrganizerEventResponse(
	event *models.Event,
	cats []models.TicketCategory,
	imgs []models.EventImage,
	docs []models.EventDocument,
) dto.OrganizerEventResponse {
	allocatedQty, hasSalesOrHolds := summarizeCategories(cats)
	return dto.OrganizerEventResponse{
		ID:                event.ID,
		OrganizerID:       event.OrganizerID,
		Name:              event.Name,
		Category:          event.Category,
		Description:       event.Description,
		StartDate:         event.StartDate,
		EndDate:           event.EndDate,
		Location:          event.Location,
		Capacity:          event.Capacity,
		Status:            event.Status,
		ReviewComments:    event.ReviewComments,
		ReviewedAt:        event.ReviewedAt,
		PublishedAt:       event.PublishedAt,
		SuspendedAt:       event.SuspendedAt,
		SuspensionReason:  event.SuspensionReason,
		AllocatedQuantity: allocatedQty,
		HasSalesOrHolds:   hasSalesOrHolds,
		TicketCategories:  dto.ToTicketCategoryResponses(cats),
		Images:            dto.ToEventImageResponses(imgs),
		Documents:         dto.ToEventDocumentResponses(docs),
		CreatedAt:         event.CreatedAt,
		UpdatedAt:         event.UpdatedAt,
	}
}

func validatePageAndLimit(rawPage, rawLimit, defaultPage, defaultLimit, maxLimit int) (int, int, error) {
	page := rawPage
	if page == 0 {
		page = defaultPage
	} else if page < 0 {
		return 0, 0, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGE",
			"Page must be greater than or equal to 1",
			map[string]string{"field": "page"},
		)
	}

	limit := rawLimit
	if limit == 0 {
		limit = defaultLimit
	} else if limit < 0 || limit > maxLimit {
		return 0, 0, domain.NewError(
			domain.ErrValidation,
			"INVALID_LIMIT",
			fmt.Sprintf("Limit must be between 1 and %d", maxLimit),
			map[string]string{"field": "limit"},
		)
	}

	return page, limit, nil
}

func buildPagination(page, limit int, total int64) dto.Pagination {
	var totalPages int64
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}
	return dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}
}
