package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

// MaxNumeric12_2Cents is the largest integer-cent value representable by PostgreSQL NUMERIC(12,2) (9,999,999,999.99).
const MaxNumeric12_2Cents int64 = 999_999_999_999

// DecimalAmount parses JSON numbers or decimal strings into exact non-negative integer cents
// and formats them as canonical 2-decimal strings ("1500.00") for PostgreSQL NUMERIC(12,2).
type DecimalAmount struct {
	Cents int64 `json:"-"`
}

func (d DecimalAmount) String() string {
	whole := d.Cents / 100
	frac := d.Cents % 100
	return fmt.Sprintf("%d.%02d", whole, frac)
}

func (d DecimalAmount) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *DecimalAmount) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("price cannot be null")
	}

	raw := string(trimmed)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		unquoted, err := strconv.Unquote(raw)
		if err != nil {
			return fmt.Errorf("invalid price string")
		}
		raw = strings.TrimSpace(unquoted)
	}

	parsed, err := ParseDecimalAmount(raw)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// ParseDecimalAmount parses a non-negative decimal string with up to 2 fractional digits into DecimalAmount.
func ParseDecimalAmount(raw string) (DecimalAmount, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DecimalAmount{}, fmt.Errorf("price is required")
	}
	if strings.HasPrefix(s, "-") {
		return DecimalAmount{}, fmt.Errorf("price cannot be negative")
	}
	s = strings.TrimPrefix(s, "+")
	if strings.ContainsAny(s, "eE") {
		return DecimalAmount{}, fmt.Errorf("scientific notation is not supported for price")
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return DecimalAmount{}, fmt.Errorf("invalid decimal format")
	}

	wholeStr := parts[0]
	if wholeStr == "" {
		return DecimalAmount{}, fmt.Errorf("invalid decimal format")
	}
	if !isASCIIOnlyDigits(wholeStr) {
		return DecimalAmount{}, fmt.Errorf("invalid integer part in price")
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil || whole < 0 {
		return DecimalAmount{}, fmt.Errorf("invalid integer part in price")
	}

	var frac int64
	if len(parts) == 2 {
		fracStr := parts[1]
		if fracStr == "" || len(fracStr) > 2 || !isASCIIOnlyDigits(fracStr) {
			return DecimalAmount{}, fmt.Errorf("price supports at most 2 decimal places")
		}
		if len(fracStr) == 1 {
			fracStr += "0"
		}
		frac, err = strconv.ParseInt(fracStr, 10, 64)
		if err != nil || frac < 0 {
			return DecimalAmount{}, fmt.Errorf("invalid fractional part in price")
		}
	}

	if whole > MaxNumeric12_2Cents/100 {
		return DecimalAmount{}, fmt.Errorf("price exceeds maximum NUMERIC(12,2) limit")
	}
	cents := whole*100 + frac
	if cents > MaxNumeric12_2Cents {
		return DecimalAmount{}, fmt.Errorf("price exceeds maximum NUMERIC(12,2) limit")
	}

	return DecimalAmount{Cents: cents}, nil
}

func isASCIIOnlyDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FormatCanonicalMoney normalizes a decimal string into a canonical 2-decimal representation ("1500.00").
func FormatCanonicalMoney(raw string) string {
	parsed, err := ParseDecimalAmount(raw)
	if err != nil {
		return raw
	}
	return parsed.String()
}

// CreateEventRequest represents the payload for POST /api/v1/events (§15.3).
type CreateEventRequest struct {
	Name        string               `json:"name" binding:"required,min=2,max=200"`
	Category    models.EventCategory `json:"category" binding:"required"`
	Description string               `json:"description" binding:"required,min=10,max=10000"`
	StartDate   time.Time            `json:"start_date" binding:"required"`
	EndDate     *time.Time           `json:"end_date" binding:"omitempty"`
	Location    string               `json:"location" binding:"required,min=2,max=500"`
	Capacity    int                  `json:"capacity" binding:"required,min=1,max=1000000"`
}

// UpdateEventRequest represents the payload for PATCH /api/v1/events/:id (§15.3).
type UpdateEventRequest struct {
	Name         *string               `json:"name" binding:"omitempty,min=2,max=200"`
	Category     *models.EventCategory `json:"category" binding:"omitempty"`
	Description  *string               `json:"description" binding:"omitempty,min=10,max=10000"`
	StartDate    *time.Time            `json:"start_date" binding:"omitempty"`
	EndDate      *time.Time            `json:"end_date" binding:"omitempty"`
	ClearEndDate bool                  `json:"clear_end_date"`
	Location     *string               `json:"location" binding:"omitempty,min=2,max=500"`
	Capacity     *int                  `json:"capacity" binding:"omitempty,min=1,max=1000000"`
}

// PublicEventsQuery represents query parameters for GET /api/v1/events (§15.3).
type PublicEventsQuery struct {
	Query    string `form:"q"`
	Category string `form:"category"`
	DateFrom string `form:"date_from"`
	DateTo   string `form:"date_to"`
	Location string `form:"location"`
	Page     int    `form:"page"`
	Limit    int    `form:"limit"`
}

// OrganizerEventsQuery represents query parameters for GET /api/v1/organizer/events (§15.3).
type OrganizerEventsQuery struct {
	Status string `form:"status"`
	Query  string `form:"q"`
	Page   int    `form:"page"`
	Limit  int    `form:"limit"`
}

// AdminEventsQuery represents query parameters for GET /api/v1/admin/events (§15.3).
type AdminEventsQuery struct {
	Status      string `form:"status"`
	OrganizerID string `form:"organizer_id"`
	Category    string `form:"category"`
	Query       string `form:"q"`
	Page        int    `form:"page"`
	Limit       int    `form:"limit"`
}

// CreateTicketCategoryRequest represents the payload for POST /api/v1/events/:id/ticket-categories (§15.3).
type CreateTicketCategoryRequest struct {
	Name          string         `json:"name" binding:"required,min=1,max=100"`
	Description   string         `json:"description" binding:"required,min=2,max=2000"`
	Price         *DecimalAmount `json:"price" binding:"required" swaggertype:"number" example:"1500.00"`
	TotalQuantity int            `json:"total_quantity" binding:"required,min=1,max=1000000"`
	IsActive      *bool          `json:"is_active"`
}

// UpdateTicketCategoryRequest represents the payload for PATCH /api/v1/events/:id/ticket-categories/:catId (§15.3).
type UpdateTicketCategoryRequest struct {
	Name          *string        `json:"name" binding:"omitempty,min=1,max=100"`
	Description   *string        `json:"description" binding:"omitempty,min=2,max=2000"`
	Price         *DecimalAmount `json:"price" swaggertype:"number" example:"1500.00"`
	TotalQuantity *int           `json:"total_quantity" binding:"omitempty,min=0,max=1000000"`
	IsActive      *bool          `json:"is_active"`
}

// TicketCategoryResponse represents a ticket tier with live inventory counts (§15.3).
type TicketCategoryResponse struct {
	ID                uuid.UUID `json:"id"`
	EventID           uuid.UUID `json:"event_id"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	Price             string    `json:"price"`
	Currency          string    `json:"currency"`
	TotalQuantity     int       `json:"total_quantity"`
	SoldQuantity      int       `json:"sold_quantity"`
	ReservedQuantity  int       `json:"reserved_quantity"`
	AvailableQuantity int       `json:"available_quantity"`
	IsActive          bool      `json:"is_active"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// ToTicketCategoryResponse converts a domain TicketCategory into a DTO.
func ToTicketCategoryResponse(tc *models.TicketCategory) TicketCategoryResponse {
	if tc == nil {
		return TicketCategoryResponse{}
	}
	return TicketCategoryResponse{
		ID:                tc.ID,
		EventID:           tc.EventID,
		Name:              tc.Name,
		Description:       tc.Description,
		Price:             FormatCanonicalMoney(tc.Price),
		Currency:          tc.Currency,
		TotalQuantity:     tc.TotalQuantity,
		SoldQuantity:      tc.SoldQuantity,
		ReservedQuantity:  tc.ReservedQuantity,
		AvailableQuantity: tc.AvailableQuantity(),
		IsActive:          tc.IsActive,
		CreatedAt:         tc.CreatedAt,
		UpdatedAt:         tc.UpdatedAt,
	}
}

// ToTicketCategoryResponses converts a slice of domain ticket categories into a non-nil DTO slice.
func ToTicketCategoryResponses(cats []models.TicketCategory) []TicketCategoryResponse {
	out := make([]TicketCategoryResponse, 0, len(cats))
	for i := range cats {
		out = append(out, ToTicketCategoryResponse(&cats[i]))
	}
	return out
}

// EventDocumentResponse is the client-safe representation of an event legal permit (§15.3).
// StorageKey is strictly omitted and never returned on public endpoints.
type EventDocumentResponse struct {
	ID           uuid.UUID `json:"id"`
	EventID      uuid.UUID `json:"event_id"`
	DocumentType string    `json:"document_type"`
	FileName     string    `json:"file_name"`
	MimeType     string    `json:"mime_type"`
	FileSize     int64     `json:"file_size"`
	UploadedAt   time.Time `json:"uploaded_at"`
}

// ToEventDocumentResponse converts a domain EventDocument into a client-safe DTO.
func ToEventDocumentResponse(d *models.EventDocument) EventDocumentResponse {
	if d == nil {
		return EventDocumentResponse{}
	}
	return EventDocumentResponse{
		ID:           d.ID,
		EventID:      d.EventID,
		DocumentType: d.DocumentType,
		FileName:     d.FileName,
		MimeType:     d.MimeType,
		FileSize:     d.FileSize,
		UploadedAt:   d.UploadedAt,
	}
}

// ToEventDocumentResponses converts a slice of domain event documents into a non-nil DTO slice.
func ToEventDocumentResponses(docs []models.EventDocument) []EventDocumentResponse {
	out := make([]EventDocumentResponse, 0, len(docs))
	for i := range docs {
		out = append(out, ToEventDocumentResponse(&docs[i]))
	}
	return out
}

// EventImageResponse is the client-safe representation of a promotional event image (§15.3).
// StorageKey is strictly omitted.
type EventImageResponse struct {
	ID         uuid.UUID `json:"id"`
	EventID    uuid.UUID `json:"event_id"`
	FileName   string    `json:"file_name"`
	MimeType   string    `json:"mime_type"`
	FileSize   int64     `json:"file_size"`
	IsPrimary  bool      `json:"is_primary"`
	URL        string    `json:"url"`
	UploadedAt time.Time `json:"uploaded_at"`
}

// BuildEventImageURL constructs the public/authorized binary streaming path for an event image.
func BuildEventImageURL(eventID, imageID uuid.UUID) string {
	return fmt.Sprintf("/api/v1/events/%s/images/%s", eventID.String(), imageID.String())
}

// ToEventImageResponse converts a domain EventImage into a client-safe DTO.
func ToEventImageResponse(img *models.EventImage) EventImageResponse {
	if img == nil {
		return EventImageResponse{}
	}
	return EventImageResponse{
		ID:         img.ID,
		EventID:    img.EventID,
		FileName:   img.FileName,
		MimeType:   img.MimeType,
		FileSize:   img.FileSize,
		IsPrimary:  img.IsPrimary,
		URL:        BuildEventImageURL(img.EventID, img.ID),
		UploadedAt: img.UploadedAt,
	}
}

// ToEventImageResponses converts a slice of domain event images into a non-nil DTO slice.
func ToEventImageResponses(imgs []models.EventImage) []EventImageResponse {
	out := make([]EventImageResponse, 0, len(imgs))
	for i := range imgs {
		out = append(out, ToEventImageResponse(&imgs[i]))
	}
	return out
}

// PublicEventOrganizerSummary exposes public organization identity on approved event cards.
type PublicEventOrganizerSummary struct {
	ID               uuid.UUID `json:"id"`
	OrganizationName string    `json:"organization_name"`
}

// PublicEventSummaryResponse is the public listing card representation for APPROVED events (FR-07).
type PublicEventSummaryResponse struct {
	ID               uuid.UUID                    `json:"id"`
	Name             string                       `json:"name"`
	Category         models.EventCategory         `json:"category"`
	Description      string                       `json:"description"`
	StartDate        time.Time                    `json:"start_date"`
	EndDate          *time.Time                   `json:"end_date"`
	Location         string                       `json:"location"`
	Capacity         int                          `json:"capacity"`
	Status           models.EventStatus           `json:"status"`
	PublishedAt      *time.Time                   `json:"published_at"`
	IsPurchasable    bool                         `json:"is_purchasable"`
	StartingPrice    *string                      `json:"starting_price"`
	Currency         string                       `json:"currency"`
	AvailableTickets int                          `json:"available_tickets"`
	PrimaryImageID   *uuid.UUID                   `json:"primary_image_id"`
	PrimaryImageURL  *string                      `json:"primary_image_url"`
	Organizer        *PublicEventOrganizerSummary `json:"organizer,omitempty"`
}

// PublicEventDetailResponse is the public event detail view (FR-07).
// Private event_documents, review_comments, and suspension_reason are strictly omitted.
type PublicEventDetailResponse struct {
	PublicEventSummaryResponse
	Images           []EventImageResponse     `json:"images"`
	TicketCategories []TicketCategoryResponse `json:"ticket_categories"`
}

// EventOrganizerDetailSummary provides organization context for Admin event moderation views.
type EventOrganizerDetailSummary struct {
	ID               uuid.UUID             `json:"id"`
	UserID           uuid.UUID             `json:"user_id"`
	OrganizationName string                `json:"organization_name"`
	ApprovalStatus   models.ApprovalStatus `json:"approval_status"`
	ContactEmail     string                `json:"contact_email"`
}

// OrganizerEventResponse is the full organizer-facing event view (FR-05).
type OrganizerEventResponse struct {
	ID                uuid.UUID                `json:"id"`
	OrganizerID       uuid.UUID                `json:"organizer_id"`
	Name              string                   `json:"name"`
	Category          models.EventCategory     `json:"category"`
	Description       string                   `json:"description"`
	StartDate         time.Time                `json:"start_date"`
	EndDate           *time.Time               `json:"end_date"`
	Location          string                   `json:"location"`
	Capacity          int                      `json:"capacity"`
	Status            models.EventStatus       `json:"status"`
	ReviewComments    *string                  `json:"review_comments"`
	ReviewedAt        *time.Time               `json:"reviewed_at"`
	PublishedAt       *time.Time               `json:"published_at"`
	SuspendedAt       *time.Time               `json:"suspended_at"`
	SuspensionReason  *string                  `json:"suspension_reason"`
	AllocatedQuantity int                      `json:"allocated_quantity"`
	HasSalesOrHolds   bool                     `json:"has_sales_or_holds"`
	TicketCategories  []TicketCategoryResponse `json:"ticket_categories"`
	Images            []EventImageResponse     `json:"images"`
	Documents         []EventDocumentResponse  `json:"documents"`
	CreatedAt         time.Time                `json:"created_at"`
	UpdatedAt         time.Time                `json:"updated_at"`
}

// AdminEventResponse is the full admin-facing event moderation view (FR-06).
type AdminEventResponse struct {
	OrganizerEventResponse
	ReviewedBy  *uuid.UUID                   `json:"reviewed_by"`
	SuspendedBy *uuid.UUID                   `json:"suspended_by"`
	Organizer   *EventOrganizerDetailSummary `json:"organizer,omitempty"`
}

// ApproveEventRequest represents the optional payload for PATCH /api/v1/admin/events/:id/approve (§15.3).
type ApproveEventRequest struct {
	Comments *string `json:"comments" binding:"omitempty,max=1000"`
}

// RequestEventChangesRequest represents the payload for PATCH /api/v1/admin/events/:id/request-changes (§15.3).
type RequestEventChangesRequest struct {
	Comments string `json:"comments" binding:"required,min=3,max=1000"`
}

// RejectEventRequest represents the payload for PATCH /api/v1/admin/events/:id/reject (§15.3).
type RejectEventRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=1000"`
}

// SuspendEventRequest represents the payload for PATCH /api/v1/admin/events/:id/suspend (§15.3).
type SuspendEventRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=1000"`
}

// UnsuspendEventRequest represents the optional payload for PATCH /api/v1/admin/events/:id/unsuspend (§15.3).
type UnsuspendEventRequest struct {
	Comments *string `json:"comments" binding:"omitempty,max=1000"`
}
