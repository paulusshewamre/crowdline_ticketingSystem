package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

type stubAuditLogService struct {
	fn func(ctx context.Context, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, dto.Pagination, error)
}

func (s *stubAuditLogService) ListAuditLogs(ctx context.Context, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, dto.Pagination, error) {
	return s.fn(ctx, q)
}

func TestAuditLogHandlerRBACAndQuery(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	adminID := uuid.New()
	orgUserID := uuid.New()

	svc := &stubAuditLogService{
		fn: func(_ context.Context, q dto.AuditLogListQuery) ([]dto.AuditLogResponse, dto.Pagination, error) {
			if q.UserID == "bad" {
				return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_USER_ID", "bad uuid", nil)
			}
			return []dto.AuditLogResponse{
				{
					ID:         uuid.New(),
					Action:     "COMMISSION_RULE_CREATED",
					EntityType: "commission_rule",
					Details:    map[string]any{"new_rate": "5.00"},
					CreatedAt:  time.Now().UTC(),
				},
			}, dto.Pagination{Page: 1, Limit: 20, Total: 1, TotalPages: 1}, nil
		},
	}

	h := NewAuditLogHandler(svc)

	// Non-admin returns 403
	rOrg := gin.New()
	rOrg.GET("/api/v1/admin/audit-logs", injectTestAuth(models.RoleOrganizer, orgUserID), middleware.RequireRole(models.RoleAdmin), h.ListAuditLogs)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs", nil)
	rec := httptest.NewRecorder()
	rOrg.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)

	// Admin succeeds and gets paginated envelope
	rAdm := gin.New()
	rAdm.GET("/api/v1/admin/audit-logs", injectTestAuth(models.RoleAdmin, adminID), middleware.RequireRole(models.RoleAdmin), h.ListAuditLogs)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs?entity_type=commission_rule&page=1&limit=20", nil)
	rec = httptest.NewRecorder()
	rAdm.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var env dto.SuccessResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.NotNil(t, env.Pagination)
	require.Equal(t, int64(1), env.Pagination.Total)

	// Invalid filter returns 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs?user_id=bad", nil)
	rec = httptest.NewRecorder()
	rAdm.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
