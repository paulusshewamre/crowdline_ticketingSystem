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

type stubOrderService struct {
	checkoutFn func(ctx context.Context, customerID uuid.UUID, reservationID uuid.UUID, ipAddress *string) (*dto.OrderResponse, error)
	getFn      func(ctx context.Context, actorID uuid.UUID, actorRole models.UserRole, orderID uuid.UUID) (*dto.OrderResponse, error)
	listMyFn   func(ctx context.Context, customerID uuid.UUID, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error)
	listAdmFn  func(ctx context.Context, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error)
	resolveFn  func(ctx context.Context, adminID uuid.UUID, orderID uuid.UUID, req dto.ResolveRefundRequest, ipAddress *string) (*dto.OrderResponse, error)
}

func (s *stubOrderService) CheckoutReservation(ctx context.Context, cid, rid uuid.UUID, ip *string) (*dto.OrderResponse, error) {
	return s.checkoutFn(ctx, cid, rid, ip)
}
func (s *stubOrderService) GetOrder(ctx context.Context, aid uuid.UUID, role models.UserRole, oid uuid.UUID) (*dto.OrderResponse, error) {
	return s.getFn(ctx, aid, role, oid)
}
func (s *stubOrderService) ListMyOrders(ctx context.Context, cid uuid.UUID, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
	return s.listMyFn(ctx, cid, q)
}
func (s *stubOrderService) ListAdminOrders(ctx context.Context, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
	return s.listAdmFn(ctx, q)
}
func (s *stubOrderService) ResolveManualRefund(ctx context.Context, admID, oid uuid.UUID, req dto.ResolveRefundRequest, ip *string) (*dto.OrderResponse, error) {
	return s.resolveFn(ctx, admID, oid, req, ip)
}

func TestOrderHandlerEndpoints(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	custID := uuid.New()
	adminID := uuid.New()
	resID := uuid.New()
	ordID := uuid.New()
	now := time.Now().UTC()

	sampleOrder := &dto.OrderResponse{
		ID:            ordID,
		OrderNumber:   "ORD-2026-00001111",
		CustomerID:    custID,
		EventID:       uuid.New(),
		ReservationID: resID,
		TotalAmount:   "500.00",
		Currency:      "ETB",
		Status:        models.OrderStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	svc := &stubOrderService{
		checkoutFn: func(_ context.Context, cid, rid uuid.UUID, _ *string) (*dto.OrderResponse, error) {
			require.Equal(t, custID, cid)
			require.Equal(t, resID, rid)
			return sampleOrder, nil
		},
		getFn: func(_ context.Context, aid uuid.UUID, _ models.UserRole, oid uuid.UUID) (*dto.OrderResponse, error) {
			if oid != ordID {
				return nil, domain.ErrNotFound
			}
			require.Equal(t, custID, aid)
			return sampleOrder, nil
		},
		listMyFn: func(_ context.Context, cid uuid.UUID, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
			require.Equal(t, custID, cid)
			return []dto.OrderResponse{*sampleOrder}, 1, 1, 20, nil
		},
		listAdmFn: func(_ context.Context, q dto.OrderListQuery) ([]dto.OrderResponse, int64, int, int, error) {
			return []dto.OrderResponse{*sampleOrder}, 1, 1, 20, nil
		},
		resolveFn: func(_ context.Context, aid, oid uuid.UUID, req dto.ResolveRefundRequest, _ *string) (*dto.OrderResponse, error) {
			require.Equal(t, adminID, aid)
			require.Equal(t, ordID, oid)
			cp := *sampleOrder
			cp.Status = models.OrderStatusRefunded
			return &cp, nil
		},
	}

	h := NewOrderHandler(svc)

	newEngine := func(userID uuid.UUID, role models.UserRole) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			if userID != uuid.Nil {
				c.Set(middleware.ContextKeyUserID, userID)
				c.Set(middleware.ContextKeyUserRole, role)
			}
			c.Next()
		})
		r.POST("/api/v1/reservations/:id/checkout", h.CheckoutReservation)
		r.GET("/api/v1/orders", h.ListMyOrders)
		r.GET("/api/v1/orders/:id", h.GetOrder)
		r.GET("/api/v1/admin/orders", h.AdminListOrders)
		r.POST("/api/v1/admin/orders/:id/resolve-refund", h.AdminResolveRefund)
		return r
	}

	rCust := newEngine(custID, models.RoleCustomer)

	// Checkout 201
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reservations/"+resID.String()+"/checkout", nil)
	rCust.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// Invalid reservation ID -> 400
	wBad := httptest.NewRecorder()
	rCust.ServeHTTP(wBad, httptest.NewRequest(http.MethodPost, "/api/v1/reservations/bad-uuid/checkout", nil))
	require.Equal(t, http.StatusBadRequest, wBad.Code)

	// List orders 200 with pagination
	wList := httptest.NewRecorder()
	rCust.ServeHTTP(wList, httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil))
	require.Equal(t, http.StatusOK, wList.Code)
	var listResp dto.SuccessResponse
	require.NoError(t, json.Unmarshal(wList.Body.Bytes(), &listResp))
	require.NotNil(t, listResp.Pagination)
	require.Equal(t, int64(1), listResp.Pagination.Total)

	// Get order 200
	wGet := httptest.NewRecorder()
	rCust.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/api/v1/orders/"+ordID.String(), nil))
	require.Equal(t, http.StatusOK, wGet.Code)

	// Admin resolve refund 200
	rAdm := newEngine(adminID, models.RoleAdmin)
	body, _ := json.Marshal(dto.ResolveRefundRequest{ResolutionNotes: "Settled manually via bank"})
	wAdm := httptest.NewRecorder()
	reqAdm := httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders/"+ordID.String()+"/resolve-refund", bytes.NewReader(body))
	reqAdm.Header.Set("Content-Type", "application/json")
	rAdm.ServeHTTP(wAdm, reqAdm)
	require.Equal(t, http.StatusOK, wAdm.Code)
}
