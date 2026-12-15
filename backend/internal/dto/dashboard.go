package dto

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

// ParseDateRange parses optional `from` and `to` query parameters (YYYY-MM-DD or RFC3339).
// For date-only values (`YYYY-MM-DD`), `from` starts at 00:00:00 UTC and `to` ends at 23:59:59.999999999 UTC.
func ParseDateRange(fromRaw, toRaw string) (*time.Time, *time.Time, error) {
	var fromPtr *time.Time
	var toPtr *time.Time

	if s := strings.TrimSpace(fromRaw); s != "" {
		parsed, err := parseFlexibleTime(s, false)
		if err != nil {
			return nil, nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_DATE_RANGE",
				"from must be formatted as YYYY-MM-DD or RFC3339 timestamp",
				map[string]string{"field": "from"},
			)
		}
		fromPtr = &parsed
	}

	if s := strings.TrimSpace(toRaw); s != "" {
		parsed, err := parseFlexibleTime(s, true)
		if err != nil {
			return nil, nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_DATE_RANGE",
				"to must be formatted as YYYY-MM-DD or RFC3339 timestamp",
				map[string]string{"field": "to"},
			)
		}
		toPtr = &parsed
	}

	if fromPtr != nil && toPtr != nil && fromPtr.After(*toPtr) {
		return nil, nil, domain.NewError(
			domain.ErrValidation,
			"INVALID_DATE_RANGE",
			"from date must be on or before to date",
			map[string]string{"field": "from"},
		)
	}

	return fromPtr, toPtr, nil
}

func parseFlexibleTime(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.DateOnly, raw); err == nil {
		u := t.UTC()
		if endOfDay {
			return time.Date(u.Year(), u.Month(), u.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), time.UTC), nil
		}
		return u, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("invalid time format")
}

// FormatCents formats signed integer minor units into canonical 2-decimal strings without float arithmetic.
func FormatCents(cents int64) string {
	if cents < 0 {
		abs := uint64(-cents)
		return fmt.Sprintf("-%d.%02d", abs/100, abs%100)
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

type DateRangeFilter struct {
	From *time.Time `json:"from,omitempty"`
	To   *time.Time `json:"to,omitempty"`
}

type OrganizerEventCounts struct {
	Total            int64 `json:"total"`
	Draft            int64 `json:"draft"`
	PendingReview    int64 `json:"pending_review"`
	ChangesRequested int64 `json:"changes_requested"`
	Approved         int64 `json:"approved"`
	Rejected         int64 `json:"rejected"`
	Suspended        int64 `json:"suspended"`
}

type OrganizerTicketMetrics struct {
	TotalSold      int64 `json:"total_sold"`
	TotalAvailable int64 `json:"total_available"`
	TotalReserved  int64 `json:"total_reserved"`
	TotalCheckedIn int64 `json:"total_checked_in"`
}

type OrganizerFinancialMetrics struct {
	SuccessfulTransactions   int64  `json:"successful_transactions"`
	GrossSalesAmount         string `json:"gross_sales_amount"`
	PlatformCommissionAmount string `json:"platform_commission_amount"`
	NetOrganizerRevenue      string `json:"net_organizer_revenue"`
}

type CategorySalesPoint struct {
	CategoryName string `json:"category_name"`
	TicketsSold  int64  `json:"tickets_sold"`
	GrossAmount  string `json:"gross_amount"`
	Percentage   string `json:"percentage"`
}

type OrganizerEventPerformanceRow struct {
	EventID           uuid.UUID          `json:"event_id"`
	EventName         string             `json:"event_name"`
	Status            models.EventStatus `json:"status"`
	Capacity          int                `json:"capacity"`
	SoldQuantity      int64              `json:"sold_quantity"`
	CheckedInQuantity int64              `json:"checked_in_quantity"`
	AvailableQuantity int64              `json:"available_quantity"`
	NetRevenue        string             `json:"net_revenue"`
}

type OrganizerRecentTransactionRow struct {
	OrderID          uuid.UUID          `json:"order_id"`
	OrderNumber      string             `json:"order_number"`
	PaymentReference *string            `json:"payment_reference,omitempty"`
	EventID          uuid.UUID          `json:"event_id"`
	EventName        string             `json:"event_name"`
	CategorySummary  string             `json:"category_summary"`
	Status           models.OrderStatus `json:"status"`
	GrossAmount      string             `json:"gross_amount"`
	CommissionAmount string             `json:"commission_amount"`
	NetAmount        string             `json:"net_amount"`
	CreatedAt        time.Time          `json:"created_at"`
}

type OrganizerDashboardResponse struct {
	ApprovalStatus     models.ApprovalStatus           `json:"approval_status"`
	OrganizationName   string                          `json:"organization_name"`
	Currency           string                          `json:"currency"`
	Filter             DateRangeFilter                 `json:"filter"`
	EventCounts        OrganizerEventCounts            `json:"event_counts"`
	TicketMetrics      OrganizerTicketMetrics          `json:"ticket_metrics"`
	Financials         OrganizerFinancialMetrics       `json:"financials"`
	SalesByCategory    []CategorySalesPoint            `json:"sales_by_category"`
	EventPerformance   []OrganizerEventPerformanceRow  `json:"event_performance"`
	RecentTransactions []OrganizerRecentTransactionRow `json:"recent_transactions"`
}

type AdminOrganizerCounts struct {
	Total    int64 `json:"total"`
	Approved int64 `json:"approved"`
	Pending  int64 `json:"pending"`
	Rejected int64 `json:"rejected"`
}

type AdminCustomerTicketMetrics struct {
	TotalCustomers   int64 `json:"total_customers"`
	ActiveCustomers  int64 `json:"active_customers"`
	TotalTicketsSold int64 `json:"total_tickets_sold"`
	TotalTicketsUsed int64 `json:"total_tickets_used"`
}

type AdminFinancialMetrics struct {
	SuccessfulPayments          int64  `json:"successful_payments"`
	FailedPayments              int64  `json:"failed_payments"`
	PendingOrUnknownPayments    int64  `json:"pending_or_unknown_payments"`
	RefundRequiredOrders        int64  `json:"refund_required_orders"`
	GrossTransactionVolume      string `json:"gross_transaction_volume"`
	TotalPlatformCommission     string `json:"total_platform_commission"`
	NetOrganizerPayoutLiability string `json:"net_organizer_payout_liability"`
}

type VolumeSeriesPoint struct {
	Date             string `json:"date"`
	GrossVolume      string `json:"gross_volume"`
	CommissionAmount string `json:"commission_amount"`
	SuccessfulCount  int64  `json:"successful_count"`
}

type AdminTopOrganizerRow struct {
	OrganizerID      uuid.UUID `json:"organizer_id"`
	OrganizationName string    `json:"organization_name"`
	ApprovedEvents   int64     `json:"approved_events"`
	TicketsSold      int64     `json:"tickets_sold"`
	GrossVolume      string    `json:"gross_volume"`
	CommissionAmount string    `json:"commission_amount"`
}

type AdminTopEventRow struct {
	EventID           uuid.UUID          `json:"event_id"`
	EventName         string             `json:"event_name"`
	Location          string             `json:"location"`
	OrganizationName  string             `json:"organization_name"`
	Status            models.EventStatus `json:"status"`
	SoldQuantity      int64              `json:"sold_quantity"`
	Capacity          int                `json:"capacity"`
	CheckedInQuantity int64              `json:"checked_in_quantity"`
	GrossVolume       string             `json:"gross_volume"`
}

type AdminDashboardResponse struct {
	Currency                   string                     `json:"currency"`
	Filter                     DateRangeFilter            `json:"filter"`
	OrganizerCounts            AdminOrganizerCounts       `json:"organizer_counts"`
	EventCounts                OrganizerEventCounts       `json:"event_counts"`
	CustomerAndTicketMetrics   AdminCustomerTicketMetrics `json:"customer_and_ticket_metrics"`
	PaymentAndFinancialMetrics AdminFinancialMetrics      `json:"payment_and_financial_metrics"`
	VolumeSeries               []VolumeSeriesPoint        `json:"volume_series"`
	TopOrganizers              []AdminTopOrganizerRow     `json:"top_organizers"`
	TopEvents                  []AdminTopEventRow         `json:"top_events"`
}

type AdminPaymentListQuery struct {
	Status  string `form:"status"`
	OrderID string `form:"order_id"`
	Query   string `form:"q"`
	From    string `form:"from"`
	To      string `form:"to"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

type AdminPaymentListItem struct {
	ID                uuid.UUID            `json:"id"`
	OrderID           uuid.UUID            `json:"order_id"`
	OrderNumber       string               `json:"order_number"`
	OrderStatus       models.OrderStatus   `json:"order_status"`
	EventID           uuid.UUID            `json:"event_id"`
	EventName         string               `json:"event_name"`
	Provider          string               `json:"provider"`
	PaymentReference  string               `json:"payment_reference"`
	ProviderReference *string              `json:"provider_reference,omitempty"`
	Amount            string               `json:"amount"`
	Currency          string               `json:"currency"`
	Status            models.PaymentStatus `json:"status"`
	FailureReason     *string              `json:"failure_reason,omitempty"`
	VerifiedAt        *time.Time           `json:"verified_at,omitempty"`
	CreatedAt         time.Time            `json:"created_at"`
}
