package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
)

// CommissionAdminService defines admin commission rule management operations (FR-13, DEC-14).
type CommissionAdminService interface {
	ListRules(ctx context.Context, scopeRaw string, isActiveRaw string, page, limit int) ([]dto.CommissionRuleResponse, dto.Pagination, error)
	CreateOrReplaceRule(ctx context.Context, adminID uuid.UUID, req dto.CreateCommissionRuleRequest, ipAddress *string) (*dto.CommissionRuleResponse, error)
	UpdateRule(ctx context.Context, adminID uuid.UUID, ruleID uuid.UUID, req dto.UpdateCommissionRuleRequest, ipAddress *string) (*dto.CommissionRuleResponse, error)
}

// CommissionHandler exposes admin commission rule HTTP endpoints (§15.5).
type CommissionHandler struct {
	service CommissionAdminService
}

// NewCommissionHandler constructs a CommissionHandler.
func NewCommissionHandler(service CommissionAdminService) *CommissionHandler {
	return &CommissionHandler{service: service}
}

// ListRules godoc
// @Summary List commission rules ordered by active status and recency
// @Tags Admin Commissions
// @Security BearerAuth
// @Produce json
// @Param scope_type query string false "Filter by scope_type (GLOBAL, ORGANIZER, EVENT)"
// @Param is_active query bool false "Filter by active state (true, false)"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.CommissionRuleResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/commission-rules [get]
func (h *CommissionHandler) ListRules(c *gin.Context) {
	page := 1
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 {
			RespondDomainError(c, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "page must be a positive integer", nil))
			return
		}
		page = p
	}

	limit := 20
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		l, err := strconv.Atoi(raw)
		if err != nil || l < 1 || l > 100 {
			RespondDomainError(c, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "limit must be between 1 and 100", nil))
			return
		}
		limit = l
	}

	items, pagination, err := h.service.ListRules(
		c.Request.Context(),
		c.Query("scope_type"),
		c.Query("is_active"),
		page,
		limit,
	)
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}

// CreateRule godoc
// @Summary Create a commission rule and atomically deactivate any prior active rule for the same target
// @Tags Admin Commissions
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body dto.CreateCommissionRuleRequest true "Commission rule specification"
// @Success 201 {object} dto.SuccessResponse{data=dto.CommissionRuleResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/commission-rules [post]
func (h *CommissionHandler) CreateRule(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	var req dto.CreateCommissionRuleRequest
	if !bindJSON(c, &req) {
		return
	}

	created, err := h.service.CreateOrReplaceRule(c.Request.Context(), adminID, req, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	RespondSuccess(c, http.StatusCreated, created)
}

// UpdateRule godoc
// @Summary Update commission rule rate or active state
// @Tags Admin Commissions
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Commission Rule UUID"
// @Param request body dto.UpdateCommissionRuleRequest true "Updated rate and/or active state"
// @Success 200 {object} dto.SuccessResponse{data=dto.CommissionRuleResponse}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse
// @Router /api/v1/admin/commission-rules/{id} [patch]
func (h *CommissionHandler) UpdateRule(c *gin.Context) {
	adminID, ok := middleware.GetAuthUserID(c)
	if !ok {
		RespondDomainError(c, domain.ErrUnauthorized)
		return
	}

	ruleID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || ruleID == uuid.Nil {
		RespondDomainError(c, domain.NewError(domain.ErrValidation, "INVALID_RULE_ID", "Commission rule id must be a valid UUID", nil))
		return
	}

	var req dto.UpdateCommissionRuleRequest
	if !bindJSON(c, &req) {
		return
	}

	updated, err := h.service.UpdateRule(c.Request.Context(), adminID, ruleID, req, clientIPPointer(c))
	if err != nil {
		RespondDomainError(c, err)
		return
	}
	RespondSuccess(c, http.StatusOK, updated)
}
