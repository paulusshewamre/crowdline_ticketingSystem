package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

// ListPublicEvents returns unauthenticated APPROVED events matching discovery filters (FR-07, BR-02).
func (s *EventService) ListPublicEvents(
	ctx context.Context,
	query dto.PublicEventsQuery,
) ([]dto.PublicEventSummaryResponse, dto.Pagination, error) {
	page, limit, err := validatePageAndLimit(query.Page, query.Limit, defaultEventsPage, defaultEventsLimit, maxEventsLimit)
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	var categoryPtr *models.EventCategory
	if rawCat := strings.ToUpper(strings.TrimSpace(query.Category)); rawCat != "" {
		cat := models.EventCategory(rawCat)
		if !cat.IsValid() {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_CATEGORY_FILTER",
				"category must be CONCERT, FESTIVAL, EXHIBITION, SPORTS, CONFERENCE, or OTHER",
				map[string]string{"field": "category"},
			)
		}
		categoryPtr = &cat
	}

	dateFrom, err := parseFilterDate(query.DateFrom, false, "date_from")
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	dateTo, err := parseFilterDate(query.DateTo, true, "date_to")
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	if dateFrom != nil && dateTo != nil && dateTo.Before(*dateFrom) {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_DATE_RANGE",
			"date_to must be on or after date_from",
			map[string]string{"field": "date_to"},
		)
	}

	records, total, err := s.eventRepo.ListPublic(ctx, repositories.PublicEventListFilter{
		Query:    strings.TrimSpace(query.Query),
		Category: categoryPtr,
		DateFrom: dateFrom,
		DateTo:   dateTo,
		Location: strings.TrimSpace(query.Location),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	now := s.now().UTC()
	items := make([]dto.PublicEventSummaryResponse, 0, len(records))
	for i := range records {
		items = append(items, s.buildPublicEventSummary(&records[i], now))
	}

	return items, buildPagination(page, limit, total), nil
}

// GetPublicEvent retrieves full public details, promotional gallery, and active ticket tiers for an APPROVED event (FR-07, BR-02).
// Private legal documents, review_comments, and suspension_reason are never returned.
func (s *EventService) GetPublicEvent(
	ctx context.Context,
	eventID uuid.UUID,
) (dto.PublicEventDetailResponse, error) {
	if eventID == uuid.Nil {
		return dto.PublicEventDetailResponse{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	rec, err := s.eventRepo.GetPublicDetailByID(ctx, eventID)
	if err != nil {
		return dto.PublicEventDetailResponse{}, err
	}

	imgs, err := s.imgRepo.ListByEventID(ctx, eventID)
	if err != nil {
		return dto.PublicEventDetailResponse{}, err
	}

	cats, err := s.catRepo.ListByEventID(ctx, eventID, false)
	if err != nil {
		return dto.PublicEventDetailResponse{}, err
	}

	now := s.now().UTC()
	summary := s.buildPublicEventSummary(rec, now)

	// Recompute starting price / available tickets from loaded active categories when aggregate fields are absent.
	if len(cats) > 0 {
		var totalAvail int
		var minPrice *dto.DecimalAmount
		for i := range cats {
			totalAvail += cats[i].AvailableQuantity()
			if parsed, parseErr := dto.ParseDecimalAmount(cats[i].Price); parseErr == nil {
				if minPrice == nil || parsed.Cents < minPrice.Cents {
					cp := parsed
					minPrice = &cp
				}
			}
		}
		summary.AvailableTickets = totalAvail
		if minPrice != nil {
			formatted := minPrice.String()
			summary.StartingPrice = &formatted
		}
		if cats[0].Currency != "" {
			summary.Currency = cats[0].Currency
		}
	}

	if summary.PrimaryImageID == nil {
		for i := range imgs {
			if imgs[i].IsPrimary {
				id := imgs[i].ID
				url := dto.BuildEventImageURL(eventID, id)
				summary.PrimaryImageID = &id
				summary.PrimaryImageURL = &url
				break
			}
		}
	}

	return dto.PublicEventDetailResponse{
		PublicEventSummaryResponse: summary,
		Images:                     dto.ToEventImageResponses(imgs),
		TicketCategories:           dto.ToTicketCategoryResponses(cats),
	}, nil
}

// ListPublicEventTicketCategories returns active ticket tiers for an APPROVED event (FR-07).
func (s *EventService) ListPublicEventTicketCategories(
	ctx context.Context,
	eventID uuid.UUID,
) ([]dto.TicketCategoryResponse, error) {
	if eventID == uuid.Nil {
		return nil, domain.NewError(
			domain.ErrValidation,
			"INVALID_EVENT_ID",
			"Event ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
	}

	ev, err := s.eventRepo.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if ev.Status != models.EventStatusApproved {
		return nil, domain.ErrNotFound
	}

	cats, err := s.catRepo.ListByEventID(ctx, eventID, false)
	if err != nil {
		return nil, err
	}

	return dto.ToTicketCategoryResponses(cats), nil
}

func (s *EventService) buildPublicEventSummary(rec *repositories.PublicEventRecord, now time.Time) dto.PublicEventSummaryResponse {
	currency := strings.TrimSpace(rec.Currency)
	if currency == "" {
		currency = s.defaultCurrency
	}

	var startingPrice *string
	if rec.StartingPrice != nil && strings.TrimSpace(*rec.StartingPrice) != "" {
		formatted := dto.FormatCanonicalMoney(*rec.StartingPrice)
		startingPrice = &formatted
	}

	var primaryImageURL *string
	if rec.PrimaryImageID != nil && *rec.PrimaryImageID != uuid.Nil {
		u := dto.BuildEventImageURL(rec.Event.ID, *rec.PrimaryImageID)
		primaryImageURL = &u
	}

	var organizer *dto.PublicEventOrganizerSummary
	if rec.OrganizerID != uuid.Nil {
		organizer = &dto.PublicEventOrganizerSummary{
			ID:               rec.OrganizerID,
			OrganizationName: rec.OrganizerName,
		}
	}

	return dto.PublicEventSummaryResponse{
		ID:               rec.Event.ID,
		Name:             rec.Event.Name,
		Category:         rec.Event.Category,
		Description:      rec.Event.Description,
		StartDate:        rec.Event.StartDate,
		EndDate:          rec.Event.EndDate,
		Location:         rec.Event.Location,
		Capacity:         rec.Event.Capacity,
		Status:           rec.Event.Status,
		PublishedAt:      rec.Event.PublishedAt,
		IsPurchasable:    rec.Event.StartDate.After(now),
		StartingPrice:    startingPrice,
		Currency:         currency,
		AvailableTickets: rec.AvailableTickets,
		PrimaryImageID:   rec.PrimaryImageID,
		PrimaryImageURL:  primaryImageURL,
		Organizer:        organizer,
	}
}

func parseFilterDate(raw string, endOfDay bool, field string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}

	if parsedRFC, err := time.Parse(time.RFC3339, trimmed); err == nil {
		utc := parsedRFC.UTC()
		return &utc, nil
	}

	if parsedDate, err := time.Parse("2006-01-02", trimmed); err == nil {
		utc := parsedDate.UTC()
		if endOfDay {
			utc = utc.Add(24*time.Hour - time.Nanosecond)
		}
		return &utc, nil
	}

	return nil, domain.NewError(
		domain.ErrValidation,
		"INVALID_DATE_FILTER",
		field+" must be an ISO-8601 timestamp or YYYY-MM-DD date",
		map[string]string{"field": field},
	)
}
