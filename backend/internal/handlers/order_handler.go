package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

// OrderService defines checkout, customer/admin order queries, and manual refund operations (FR-10, FR-11, DEC-33).
type OrderService interface {
	CheckoutReservation(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID, ipAddress *string) (*dto.OrderResponse, error)
	GetOrder(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, orderID uuid.UUID) (*dto.OrderResponse, error)
	ListMyOrders(ctx context.Context, customerID uuid.UUID, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error)
	ListAdminOrders(ctx context.Context, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error)
	ResolveManualRefund(ctx context.Context, adminID uuid.UUID, orderID uuid.UUID, req dto.ResolveRefundRequest, ipAddress *string) (*dto.OrderResponse, error)
}

// OrderHandler exposes Phase 7 checkout, order, and admin refund resolution HTTP endpoints (§15.4).
type OrderHandler struct {
	orderService OrderService
}

// NewOrderHandler constructs an OrderHandler.
func NewOrderHandler(orderService OrderService) *OrderHandler {
	return &OrderHandler{orderService: orderService}
}

// CheckoutReservation godoc
// @Summary Convert an active ticket reservation hold into a PENDING order
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Param id path string true "Reservation UUID"
// @Success 201 {object} dto.SuccessResponse{data=dto.OrderResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/reservations/{id}/checkout [post]
func (h *OrderHandler) CheckoutReservation(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	reservationID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || reservationID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_RESERVATION_ID",
			"Reservation ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	order, err := h.orderService.CheckoutReservation(c.Request.Context(), customerID, reservationID, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusCreated, order)
}

// ListMyOrders godoc
// @Summary List orders belonging to the authenticated customer
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by order status"
// @Param event_id query string false "Filter by event UUID"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.OrderResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/orders [get]
func (h *OrderHandler) ListMyOrders(c *gin.Context) {
	customerID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var q dto.OrderListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid order query parameters", nil)
		return
	}

	items, total, page, limit, err := h.orderService.ListMyOrders(c.Request.Context(), customerID, q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, buildHandlerPagination(page, limit, total))
}

// GetOrder godoc
// @Summary Get an owned order with line items, payment attempts, and commission summary
// @Tags Orders
// @Security BearerAuth
// @Produce json
// @Param id path string true "Order UUID"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrderResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/orders/{id} [get]
func (h *OrderHandler) GetOrder(c *gin.Context) {
	actorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}
	actorRole, _ := middleware.GetAuthUserRole(c)

	orderID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || orderID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_ORDER_ID",
			"Order ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	order, err := h.orderService.GetOrder(c.Request.Context(), actorID, actorRole, orderID)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, order)
}

// AdminListOrders godoc
// @Summary List all orders for administrative monitoring and manual refund queue
// @Tags Admin Orders
// @Security BearerAuth
// @Produce json
// @Param status query string false "Filter by order status (e.g. REFUND_REQUIRED)"
// @Param event_id query string false "Filter by event UUID"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.OrderResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/orders [get]
func (h *OrderHandler) AdminListOrders(c *gin.Context) {
	var q dto.OrderListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid order query parameters", nil)
		return
	}

	items, total, page, limit, err := h.orderService.ListAdminOrders(c.Request.Context(), q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, buildHandlerPagination(page, limit, total))
}

// AdminResolveRefund godoc
// @Summary Record manual offline refund settlement for a REFUND_REQUIRED order
// @Tags Admin Orders
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Order UUID"
// @Param request body dto.ResolveRefundRequest true "Manual refund resolution details"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrderResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/orders/{id}/resolve-refund [post]
func (h *OrderHandler) AdminResolveRefund(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	orderID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || orderID == uuid.Nil {
		RespondError(
			c,
			http.StatusBadRequest,
			"INVALID_ORDER_ID",
			"Order ID must be a valid UUID",
			map[string]string{"field": "id"},
		)
		return
	}

	var req dto.ResolveRefundRequest
	if !bindJSON(c, &req) {
		return
	}

	resolved, err := h.orderService.ResolveManualRefund(c.Request.Context(), adminID, orderID, req, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resolved)
}

func buildHandlerPagination(page, limit int, total int64) dto.Pagination {
	if limit <= 0 {
		limit = 20
	}
	totalPages := int64(0)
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
