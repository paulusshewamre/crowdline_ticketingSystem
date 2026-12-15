package handlers

import (
	"bytes"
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

type stubCommissionAdminService struct {
	rules []dto.CommissionRuleResponse
}

func (s *stubCommissionAdminService) ListRules(_ context.Context, _ string, _ string, page, limit int) ([]dto.CommissionRuleResponse, dto.Pagination, error) {
	return s.rules, dto.Pagination{Page: page, Limit: limit, Total: int64(len(s.rules)), TotalPages: 1}, nil
}

func (s *stubCommissionAdminService) CreateOrReplaceRule(_ context.Context, _ uuid.UUID, req dto.CreateCommissionRuleRequest, _ *string) (*dto.CommissionRuleResponse, error) {
	_, fmtRate, err := dto.ParseRateString(req.Rate)
	if err != nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_COMMISSION_RATE", err.Error(), nil)
	}
	item := dto.CommissionRuleResponse{
		ID:         uuid.New(),
		ScopeType:  models.CommissionScopeType(req.ScopeType),
		TargetName: "Platform Global",
		Rate:       fmtRate,
		IsActive:   true,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	s.rules = append(s.rules, item)
	return &item, nil
}

func (s *stubCommissionAdminService) UpdateRule(_ context.Context, _ uuid.UUID, ruleID uuid.UUID, req dto.UpdateCommissionRuleRequest, _ *string) (*dto.CommissionRuleResponse, error) {
	if req.IsActive != nil && !*req.IsActive {
		return nil, domain.NewError(domain.ErrConflict, "LAST_ACTIVE_GLOBAL_COMMISSION_RULE", "Cannot deactivate last global rule", nil)
	}
	return &dto.CommissionRuleResponse{
		ID:         ruleID,
		ScopeType:  models.CommissionScopeGlobal,
		TargetName: "Platform Global",
		Rate:       "6.00",
		IsActive:   true,
		UpdatedAt:  time.Now().UTC(),
	}, nil
}

func injectTestAuth(role models.UserRole, userID uuid.UUID) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, userID)
		c.Set(middleware.ContextKeyUserRole, role)
		c.Next()
	}
}

func TestCommissionHandlerAdminOnlyAndEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	adminID := uuid.New()
	customerID := uuid.New()

	h := NewCommissionHandler(&stubCommissionAdminService{})
	r := gin.New()
	admin := r.Group("/api/v1/admin")
	admin.Use(injectTestAuth(models.RoleAdmin, adminID), middleware.RequireRole(models.RoleAdmin))
	admin.GET("/commission-rules", h.ListRules)
	admin.POST("/commission-rules", h.CreateRule)
	admin.PATCH("/commission-rules/:id", h.UpdateRule)

	custRouter := gin.New()
	custAdmin := custRouter.Group("/api/v1/admin")
	custAdmin.Use(injectTestAuth(models.RoleCustomer, customerID), middleware.RequireRole(models.RoleAdmin))
	custAdmin.GET("/commission-rules", h.ListRules)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/commission-rules", nil)
	rec := httptest.NewRecorder()
	custRouter.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)

	body, _ := json.Marshal(dto.CreateCommissionRuleRequest{
		ScopeType: "GLOBAL",
		Rate:      "6.00",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/commission-rules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/commission-rules", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	patchBody, _ := json.Marshal(map[string]any{"is_active": false})
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/commission-rules/"+uuid.NewString(), bytes.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusConflict, rec.Code)
}
