package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
)

// DashboardService defines organizer-isolated and admin platform dashboards plus admin payment monitoring.
type DashboardService interface {
	GetOrganizerDashboard(ctx context.Context, organizerUserID uuid.UUID, fromRaw, toRaw string) (*dto.OrganizerDashboardResponse, error)
	GetAdminDashboard(ctx context.Context, fromRaw, toRaw string) (*dto.AdminDashboardResponse, error)
	ListAdminPayments(ctx context.Context, q dto.AdminPaymentListQuery) ([]dto.AdminPaymentListItem, int64, int, int, error)
}

// DashboardHandler exposes Organizer & Admin dashboard endpoints (§15.5).
type DashboardHandler struct {
	service DashboardService
}

// NewDashboardHandler constructs a DashboardHandler.
func NewDashboardHandler(service DashboardService) *DashboardHandler {
	return &DashboardHandler{service: service}
}

// GetOrganizerDashboard godoc
// @Summary Retrieve isolated KPIs, category sales, event performance, and recent transactions for the authenticated organizer
// @Tags Organizer Dashboard
// @Security BearerAuth
// @Produce json
// @Param from query string false "Start date (YYYY-MM-DD or RFC3339 UTC)"
// @Param to query string false "End date (YYYY-MM-DD or RFC3339 UTC)"
// @Success 200 {object} dto.SuccessResponse{data=dto.OrganizerDashboardResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /api/v1/organizer/dashboard [get]
func (h *DashboardHandler) GetOrganizerDashboard(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	resp, err := h.service.GetOrganizerDashboard(c.Request.Context(), userID, c.Query("from"), c.Query("to"))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resp)
}

// GetAdminDashboard godoc
// @Summary Retrieve platform-wide operational, moderation, and financial monitoring KPIs
// @Tags Admin Dashboard
// @Security BearerAuth
// @Produce json
// @Param from query string false "Start date (YYYY-MM-DD or RFC3339 UTC)"
// @Param to query string false "End date (YYYY-MM-DD or RFC3339 UTC)"
// @Success 200 {object} dto.SuccessResponse{data=dto.AdminDashboardResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/dashboard [get]
func (h *DashboardHandler) GetAdminDashboard(c *gin.Context) {
	resp, err := h.service.GetAdminDashboard(c.Request.Context(), c.Query("from"), c.Query("to"))
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccess(c, http.StatusOK, resp)
}
