package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

type TicketService struct {
	txManager  repositories.TransactionManager
	userRepo   repositories.UserRepository
	eventRepo  repositories.EventRepository
	orgRepo    repositories.OrganizerRepository
	ticketRepo repositories.TicketRepository
	auditRepo  repositories.AuditLogRepository
	qrSigner   *utils.QRSigner
	logger     *slog.Logger
	now        func() time.Time
}

func NewTicketService(
	txManager repositories.TransactionManager,
	userRepo repositories.UserRepository,
	eventRepo repositories.EventRepository,
	orgRepo repositories.OrganizerRepository,
	ticketRepo repositories.TicketRepository,
	auditRepo repositories.AuditLogRepository,
	qrSigner *utils.QRSigner,
) (*TicketService, error) {
	if txManager == nil || userRepo == nil || eventRepo == nil ||
		ticketRepo == nil || auditRepo == nil || qrSigner == nil {
		return nil, fmt.Errorf("required TicketService dependencies cannot be nil")
	}
	return &TicketService{
		txManager:  txManager,
		userRepo:   userRepo,
		eventRepo:  eventRepo,
		orgRepo:    orgRepo,
		ticketRepo: ticketRepo,
		auditRepo:  auditRepo,
		qrSigner:   qrSigner,
		logger:     slog.Default(),
		now:        time.Now,
	}, nil
}

func (s *TicketService) SetLogger(l *slog.Logger) {
	if l != nil {
		s.logger = l
	}
}

func (s *TicketService) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func (s *TicketService) ensureActiveCustomer(ctx context.Context, customerID uuid.UUID) error {
	user, err := s.userRepo.GetByID(ctx, customerID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return err
	}
	if !user.IsActive {
		return domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Your account has been deactivated", nil)
	}
	if user.Role != models.RoleCustomer {
		return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Only customer accounts can access purchased tickets", nil)
	}
	return nil
}

func (s *TicketService) ListMyTickets(ctx context.Context, customerID uuid.UUID, q dto.TicketListQuery) ([]dto.TicketResponse, int64, int, int, error) {
	if customerID == uuid.Nil {
		return nil, 0, 0, 0, domain.ErrUnauthorized
	}
	if err := s.ensureActiveCustomer(ctx, customerID); err != nil {
		return nil, 0, 0, 0, err
	}

	page := q.Page
	if page < 1 {
		page = 1
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}

	var eventIDPtr *uuid.UUID
	if strings.TrimSpace(q.EventID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(q.EventID))
		if err != nil || parsed == uuid.Nil {
			return nil, 0, 0, 0, domain.NewError(domain.ErrValidation, "INVALID_EVENT_ID", "Invalid event_id filter", nil)
		}
		eventIDPtr = &parsed
	}

	records, total, err := s.ticketRepo.ListByCustomerID(ctx, customerID, repositories.TicketListFilter{
		EventID: eventIDPtr,
		Page:    page,
		Limit:   limit,
	})
	if err != nil {
		return nil, 0, 0, 0, err
	}

	out := make([]dto.TicketResponse, 0, len(records))
	for i := range records {
		out = append(out, toTicketResponse(&records[i]))
	}
	return out, total, page, limit, nil
}

func (s *TicketService) GetMyTicket(ctx context.Context, customerID, ticketID uuid.UUID) (*dto.TicketResponse, error) {
	if customerID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if ticketID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_TICKET_ID", "Invalid ticket ID", nil)
	}
	if err := s.ensureActiveCustomer(ctx, customerID); err != nil {
		return nil, err
	}

	rec, err := s.ticketRepo.GetDetailByIDAndCustomerID(ctx, ticketID, customerID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewError(domain.ErrNotFound, "TICKET_NOT_FOUND", "Ticket not found", nil)
		}
		return nil, err
	}

	resp := toTicketResponse(rec)
	return &resp, nil
}

func (s *TicketService) DownloadTicketPDF(ctx context.Context, customerID, ticketID uuid.UUID) ([]byte, string, error) {
	if customerID == uuid.Nil {
		return nil, "", domain.ErrUnauthorized
	}
	if ticketID == uuid.Nil {
		return nil, "", domain.NewError(domain.ErrValidation, "INVALID_TICKET_ID", "Invalid ticket ID", nil)
	}
	if err := s.ensureActiveCustomer(ctx, customerID); err != nil {
		return nil, "", err
	}

	rec, err := s.ticketRepo.GetDetailByIDAndCustomerID(ctx, ticketID, customerID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, "", domain.NewError(domain.ErrNotFound, "TICKET_NOT_FOUND", "Ticket not found", nil)
		}
		return nil, "", err
	}

	if rec.OrderStatus != models.OrderStatusConfirmed {
		return nil, "", domain.NewError(
			domain.ErrConflict,
			"TICKET_NOT_AVAILABLE",
			fmt.Sprintf("Ticket PDF is unavailable while order is in %s status", rec.OrderStatus),
			nil,
		)
	}

	if rec.Ticket.Status == models.TicketStatusCancelled || rec.Ticket.Status == models.TicketStatusSuspended {
		return nil, "", domain.NewError(
			domain.ErrConflict,
			"TICKET_NOT_AVAILABLE",
			fmt.Sprintf("Ticket PDF is unavailable because ticket status is %s", rec.Ticket.Status),
			nil,
		)
	}

	pdfBytes, err := RenderTicketPassPDF(rec)
	if err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("ticket-%s.pdf", rec.Ticket.TicketNumber)
	return pdfBytes, filename, nil
}

// VerifyAndCheckInTicket validates QR signature or ticket number, verifies actor against
// authoritative database state, locks event -> ticket, and atomically marks a VALID ticket as USED.
func (s *TicketService) VerifyAndCheckInTicket(
	ctx context.Context,
	actorID uuid.UUID,
	actorRole models.UserRole,
	eventID uuid.UUID,
	req dto.VerifyTicketRequest,
	ipAddress *string,
) (*dto.VerifyTicketResponse, error) {
	if actorID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if eventID == uuid.Nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_EVENT_ID", "Invalid event ID", nil)
	}

	qrPayload := strings.TrimSpace(req.QRPayload)
	ticketNumber := strings.TrimSpace(req.TicketNumber)
	if qrPayload == "" && ticketNumber == "" {
		return nil, domain.NewError(
			domain.ErrValidation,
			"MISSING_TICKET_IDENTIFIER",
			"Either qr_payload or ticket_number is required",
			nil,
		)
	}
	if qrPayload != "" && ticketNumber != "" {
		return nil, domain.NewError(
			domain.ErrValidation,
			"AMBIGUOUS_TICKET_IDENTIFIER",
			"Provide either qr_payload or ticket_number, not both",
			nil,
		)
	}

	var response *dto.VerifyTicketResponse

	err := s.txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		now := s.now().UTC()

		actor, err := s.userRepo.GetByID(txCtx, actorID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.ErrUnauthorized
			}
			return err
		}
		if !actor.IsActive {
			return domain.NewError(domain.ErrForbidden, "ACCOUNT_DEACTIVATED", "Account is deactivated", nil)
		}
		if actorRole != "" && actor.Role != actorRole {
			return domain.NewError(domain.ErrForbidden, "ROLE_MISMATCH", "Actor role does not match account role", nil)
		}

		// Canonical lock order: events -> tickets
		event, err := s.eventRepo.GetByIDForUpdate(txCtx, eventID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "EVENT_NOT_FOUND", "Event not found", nil)
			}
			return err
		}

		switch actor.Role {
		case models.RoleAdmin:
		case models.RoleOrganizer:
			if s.orgRepo == nil {
				return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Organizer verification is unavailable", nil)
			}
			orgProfile, orgErr := s.orgRepo.GetByUserID(txCtx, actor.ID)
			if orgErr != nil || orgProfile == nil || orgProfile.ApprovalStatus != models.ApprovalStatusApproved || orgProfile.ID != event.OrganizerID {
				return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "You are not authorized to check in tickets for this event", nil)
			}
		default:
			return domain.NewError(domain.ErrForbidden, "FORBIDDEN", "Insufficient role for ticket check-in", nil)
		}

		if event.Status != models.EventStatusApproved {
			return domain.NewError(
				domain.ErrConflict,
				"EVENT_NOT_APPROVED_FOR_CHECKIN",
				fmt.Sprintf("Check-in is not allowed while event is in %s status", event.Status),
				nil,
			)
		}

		var resolvedTicketNumber string
		var tokenHash string
		if qrPayload != "" {
			verifiedNum, ok := s.qrSigner.VerifyTicketQR(qrPayload)
			if !ok {
				if auditErr := s.writeTicketAudit(txCtx, &actor.ID, "INVALID_QR_SIGNATURE", eventID, ipAddress, map[string]any{
					"event_id": eventID.String(),
				}); auditErr != nil {
					return auditErr
				}
				return domain.NewError(
					domain.ErrValidation,
					"INVALID_QR_SIGNATURE",
					"QR code signature is invalid or malformed",
					nil,
				)
			}
			resolvedTicketNumber = verifiedNum
			sum := sha256.Sum256([]byte(qrPayload))
			tokenHash = hex.EncodeToString(sum[:])
		} else {
			resolvedTicketNumber = ticketNumber
		}

		var ticket *models.Ticket
		var ticketEventID uuid.UUID
		if tokenHash != "" {
			ticket, ticketEventID, err = s.ticketRepo.GetByQRTokenHashForUpdate(txCtx, tokenHash)
		} else {
			ticket, ticketEventID, err = s.ticketRepo.GetByTicketNumberForUpdate(txCtx, resolvedTicketNumber)
		}
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrNotFound, "TICKET_NOT_FOUND", "Ticket not found", nil)
			}
			return err
		}

		if ticketEventID != eventID {
			return domain.NewError(
				domain.ErrConflict,
				"TICKET_EVENT_MISMATCH",
				"Ticket does not belong to the specified event",
				nil,
			)
		}

		switch ticket.Status {
		case models.TicketStatusUsed:
			return domain.NewError(
				domain.ErrConflict,
				"TICKET_ALREADY_USED",
				"Ticket has already been used for entrance check-in",
				map[string]any{
					"ticket_number": ticket.TicketNumber,
					"checked_in_at": ticket.CheckedInAt,
				},
			)
		case models.TicketStatusSuspended:
			return domain.NewError(
				domain.ErrConflict,
				"TICKET_SUSPENDED",
				"Ticket is currently suspended",
				nil,
			)
		case models.TicketStatusCancelled:
			return domain.NewError(
				domain.ErrConflict,
				"TICKET_CANCELLED",
				"Ticket has been cancelled",
				nil,
			)
		case models.TicketStatusValid:
			updated, mErr := s.ticketRepo.MarkUsedIfValid(txCtx, ticket.ID, now)
			if mErr != nil {
				return mErr
			}
			if !updated {
				return domain.NewError(
					domain.ErrConflict,
					"TICKET_ALREADY_USED",
					"Ticket has already been used for entrance check-in",
					nil,
				)
			}
			ticket.Status = models.TicketStatusUsed
			ticket.CheckedInAt = &now

			if auditErr := s.writeTicketAudit(txCtx, &actor.ID, "TICKET_CHECKED_IN", ticket.ID, ipAddress, map[string]any{
				"event_id":      eventID.String(),
				"ticket_number": ticket.TicketNumber,
			}); auditErr != nil {
				return auditErr
			}

			ticketDTO := dto.TicketResponse{
				ID:             ticket.ID,
				TicketNumber:   ticket.TicketNumber,
				EventID:        eventID,
				EventName:      event.Name,
				EventStartDate: event.StartDate.UTC(),
				EventLocation:  event.Location,
				TicketSequence: ticket.TicketSequence,
				QRPayload:      ticket.QRPayload,
				Status:         ticket.Status,
				IssuedAt:       ticket.IssuedAt.UTC(),
				CheckedInAt:    ticket.CheckedInAt,
			}
			if summary, sErr := s.ticketRepo.GetSummaryByID(txCtx, ticket.ID); sErr == nil && summary != nil {
				ticketDTO = toTicketResponse(summary)
			}

			response = &dto.VerifyTicketResponse{
				Ticket:    ticketDTO,
				CheckedIn: true,
			}
			return nil
		default:
			return domain.NewError(domain.ErrConflict, "INVALID_TICKET_STATUS", "Ticket cannot be checked in", nil)
		}
	})
	if err != nil {
		return nil, err
	}
	return response, nil
}

func toTicketResponse(rec *repositories.TicketSummaryRecord) dto.TicketResponse {
	var endDate *time.Time
	if rec.EventEndDate != nil {
		t := rec.EventEndDate.UTC()
		endDate = &t
	}
	var checkedIn *time.Time
	if rec.Ticket.CheckedInAt != nil {
		t := rec.Ticket.CheckedInAt.UTC()
		checkedIn = &t
	}
	return dto.TicketResponse{
		ID:               rec.Ticket.ID,
		TicketNumber:     rec.Ticket.TicketNumber,
		OrderID:          rec.OrderID,
		OrderNumber:      rec.OrderNumber,
		OrderStatus:      rec.OrderStatus,
		EventID:          rec.EventID,
		EventName:        rec.EventName,
		EventStartDate:   rec.EventStartDate.UTC(),
		EventEndDate:     endDate,
		EventLocation:    rec.EventLocation,
		TicketCategoryID: rec.TicketCategoryID,
		TicketCategory:   rec.TicketCategory,
		TicketSequence:   rec.Ticket.TicketSequence,
		UnitPrice:        rec.UnitPrice,
		Currency:         rec.Currency,
		QRPayload:        rec.Ticket.QRPayload,
		Status:           rec.Ticket.Status,
		IssuedAt:         rec.Ticket.IssuedAt.UTC(),
		CheckedInAt:      checkedIn,
	}
}

func (s *TicketService) writeTicketAudit(ctx context.Context, userID *uuid.UUID, action string, entityID uuid.UUID, ipAddress *string, details map[string]any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("marshal ticket audit details: %w", err)
	}
	eid := entityID
	if err := s.auditRepo.Create(ctx, &models.AuditLog{
		UserID:     userID,
		Action:     action,
		EntityType: "ticket",
		EntityID:   &eid,
		Details:    b,
		IPAddress:  ipAddress,
	}); err != nil {
		return fmt.Errorf("persist ticket audit log: %w", err)
	}
	return nil
}
