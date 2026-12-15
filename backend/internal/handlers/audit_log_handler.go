package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"crowdline/backend/internal/dto"
)

// AuditLogService defines read-only administrative audit log queries (FR-18, DEC-32).
type AuditLogService interface {
	ListAuditLogs(ctx context.Context, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, dto.Pagination, error)
}

// AuditLogHandler exposes read-only administrative audit log HTTP endpoints (§15.5).
type AuditLogHandler struct {
	service AuditLogService
}

// NewAuditLogHandler constructs an AuditLogHandler.
func NewAuditLogHandler(service AuditLogService) *AuditLogHandler {
	return &AuditLogHandler{service: service}
}

// ListAuditLogs godoc
// @Summary Query the append-only audit trail chronologically with entity, action, actor, and date filters
// @Tags Admin Audit Logs
// @Security BearerAuth
// @Produce json
// @Param entity_type query string false "Filter by entity type (e.g. event, organizer_profile, order, payment, commission_rule, ticket, user)"
// @Param action query string false "Filter by action code (e.g. EVENT_SUSPENDED, COMMISSION_RULE_CREATED, REFUND_RESOLVED)"
// @Param user_id query string false "Filter by actor user UUID"
// @Param from query string false "Start date (YYYY-MM-DD or RFC3339 UTC)"
// @Param to query string false "End date (YYYY-MM-DD or RFC3339 UTC)"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Items per page (default 20, max 100)"
// @Success 200 {object} dto.SuccessResponse{data=[]dto.AuditLogResponse,pagination=dto.Pagination}
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Router /api/v1/admin/audit-logs [get]
func (h *AuditLogHandler) ListAuditLogs(c *gin.Context) {
	var q dto.AuditLogListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		RespondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid audit log query parameters", nil)
		return
	}

	items, pagination, err := h.service.ListAuditLogs(c.Request.Context(), q)
	if err != nil {
		RespondDomainError(c, err)
		return
	}

	RespondSuccessWithPagination(c, http.StatusOK, items, pagination)
}
