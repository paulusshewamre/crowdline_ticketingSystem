package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

type OrderItemResponse struct {
	ID                 uuid.UUID `json:"id"`
	TicketCategoryID   uuid.UUID `json:"ticket_category_id"`
	TicketCategoryName string    `json:"ticket_category_name,omitempty"`
	Quantity           int       `json:"quantity"`
	UnitPrice          string    `json:"unit_price"`
	LineTotal          string    `json:"line_total"`
}

type PaymentSummaryResponse struct {
	ID                uuid.UUID            `json:"id"`
	OrderID           uuid.UUID            `json:"order_id"`
	Provider          string               `json:"provider"`
	PaymentReference  string               `json:"payment_reference"`
	ProviderReference *string              `json:"provider_reference,omitempty"`
	IdempotencyKey    string               `json:"idempotency_key"`
	Amount            string               `json:"amount"`
	Currency          string               `json:"currency"`
	Status            models.PaymentStatus `json:"status"`
	FailureReason     *string              `json:"failure_reason,omitempty"`
	VerifiedAt        *time.Time           `json:"verified_at,omitempty"`
	CreatedAt         time.Time            `json:"created_at"`
}

type CommissionSummaryResponse struct {
	ID                 uuid.UUID `json:"id"`
	CommissionRuleID   uuid.UUID `json:"commission_rule_id"`
	GrossAmount        string    `json:"gross_amount"`
	Currency           string    `json:"currency"`
	CommissionRate     string    `json:"commission_rate"`
	CommissionAmount   string    `json:"commission_amount"`
	OrganizerNetAmount string    `json:"organizer_net_amount"`
	CreatedAt          time.Time `json:"created_at"`
}

type OrderResponse struct {
	ID               uuid.UUID                  `json:"id"`
	OrderNumber      string                     `json:"order_number"`
	CustomerID       uuid.UUID                  `json:"customer_id"`
	EventID          uuid.UUID                  `json:"event_id"`
	ReservationID    uuid.UUID                  `json:"reservation_id"`
	TotalAmount      string                     `json:"total_amount"`
	Currency         string                     `json:"currency"`
	Status           models.OrderStatus         `json:"status"`
	CreatedAt        time.Time                  `json:"created_at"`
	UpdatedAt        time.Time                  `json:"updated_at"`
	Items            []OrderItemResponse        `json:"items,omitempty"`
	Payments         []PaymentSummaryResponse   `json:"payments,omitempty"`
	CommissionRecord *CommissionSummaryResponse `json:"commission_record,omitempty"`
}

type OrderListQuery struct {
	Status  string `form:"status"`
	EventID string `form:"event_id"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

type ResolveRefundRequest struct {
	ResolutionNotes   string  `json:"resolution_notes" binding:"required,min=3,max=1000"`
	ExternalRefundRef *string `json:"external_refund_ref" binding:"omitempty,max=200"`
}

func ToOrderResponse(
	order *models.Order,
	items []models.OrderItem,
	payments []models.Payment,
	comm *models.CommissionRecord,
) OrderResponse {
	itemDTOs := make([]OrderItemResponse, 0, len(items))
	for _, it := range items {
		catName := ""
		if it.TicketCategory != nil {
			catName = it.TicketCategory.Name
		}
		itemDTOs = append(itemDTOs, OrderItemResponse{
			ID:                 it.ID,
			TicketCategoryID:   it.TicketCategoryID,
			TicketCategoryName: catName,
			Quantity:           it.Quantity,
			UnitPrice:          it.UnitPrice,
			LineTotal:          it.LineTotal,
		})
	}

	var payDTOs []PaymentSummaryResponse
	if len(payments) > 0 {
		payDTOs = make([]PaymentSummaryResponse, 0, len(payments))
		for _, p := range payments {
			payDTOs = append(payDTOs, ToPaymentResponse(&p))
		}
	}

	var commDTO *CommissionSummaryResponse
	if comm != nil {
		commDTO = &CommissionSummaryResponse{
			ID:                 comm.ID,
			CommissionRuleID:   comm.CommissionRuleID,
			GrossAmount:        comm.GrossAmount,
			Currency:           comm.Currency,
			CommissionRate:     comm.CommissionRate,
			CommissionAmount:   comm.CommissionAmount,
			OrganizerNetAmount: comm.OrganizerNetAmount,
			CreatedAt:          comm.CreatedAt.UTC(),
		}
	}

	return OrderResponse{
		ID:               order.ID,
		OrderNumber:      order.OrderNumber,
		CustomerID:       order.CustomerID,
		EventID:          order.EventID,
		ReservationID:    order.ReservationID,
		TotalAmount:      order.TotalAmount,
		Currency:         order.Currency,
		Status:           order.Status,
		CreatedAt:        order.CreatedAt.UTC(),
		UpdatedAt:        order.UpdatedAt.UTC(),
		Items:            itemDTOs,
		Payments:         payDTOs,
		CommissionRecord: commDTO,
	}
}
