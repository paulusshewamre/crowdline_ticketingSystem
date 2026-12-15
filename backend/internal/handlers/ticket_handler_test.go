package handlers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

type stubTicketService struct {
	listFn     func(ctx context.Context, customerID uuid.UUID, q dto.TicketListQuery) ([]dto.TicketResponse, int64, int, int, error)
	getFn      func(ctx context.Context, customerID, ticketID uuid.UUID) (*dto.TicketResponse, error)
	downloadFn func(ctx context.Context, customerID, ticketID uuid.UUID) ([]byte, string, error)
	verifyFn   func(ctx context.Context, actorID uuid.UUID, role models.UserRole, eventID uuid.UUID, req dto.VerifyTicketRequest, ip *string) (*dto.VerifyTicketResponse, error)
}

func (s *stubTicketService) ListMyTickets(ctx context.Context, cid uuid.UUID, q dto.TicketListQuery) ([]dto.TicketResponse, int64, int, int, error) {
	return s.listFn(ctx, cid, q)
}
func (s *stubTicketService) GetMyTicket(ctx context.Context, cid, tid uuid.UUID) (*dto.TicketResponse, error) {
	return s.getFn(ctx, cid, tid)
}
func (s *stubTicketService) DownloadTicketPDF(ctx context.Context, cid, tid uuid.UUID) ([]byte, string, error) {
	return s.downloadFn(ctx, cid, tid)
}
func (s *stubTicketService) VerifyAndCheckInTicket(ctx context.Context, aid uuid.UUID, role models.UserRole, eid uuid.UUID, req dto.VerifyTicketRequest, ip *string) (*dto.VerifyTicketResponse, error) {
	return s.verifyFn(ctx, aid, role, eid, req, ip)
}

func TestTicketHandlerEndpointsAndPDFDisposition(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	custID := uuid.New()
	orgID := uuid.New()
	eventID := uuid.New()
	ticketID := uuid.New()
	now := time.Now().UTC()

	sampleTicket := dto.TicketResponse{
		ID:             ticketID,
		TicketNumber:   "TKT-ABCDEF123456",
		OrderID:        uuid.New(),
		OrderNumber:    "ORD-2026-11112222",
		OrderStatus:    models.OrderStatusConfirmed,
		EventID:        eventID,
		EventName:      "Addis Jazz Night",
		EventStartDate: now.Add(24 * time.Hour),
		EventLocation:  "Ghion Hotel",
		TicketCategory: "VIP",
		TicketSequence: 1,
		UnitPrice:      "750.00",
		Currency:       "ETB",
		QRPayload:      "v1.TKT-ABCDEF123456.sig",
		Status:         models.TicketStatusValid,
		IssuedAt:       now,
	}

	svc := &stubTicketService{
		listFn: func(_ context.Context, cid uuid.UUID, _ dto.TicketListQuery) ([]dto.TicketResponse, int64, int, int, error) {
			require.Equal(t, custID, cid)
			return []dto.TicketResponse{sampleTicket}, 1, 1, 20, nil
		},
		getFn: func(_ context.Context, cid, tid uuid.UUID) (*dto.TicketResponse, error) {
			require.Equal(t, custID, cid)
			require.Equal(t, ticketID, tid)
			return &sampleTicket, nil
		},
		downloadFn: func(_ context.Context, cid, tid uuid.UUID) ([]byte, string, error) {
			require.Equal(t, custID, cid)
			require.Equal(t, ticketID, tid)
			// Return unsanitized filename to verify Content-Disposition sanitization
			return []byte("%PDF-1.4\nfake"), "ticket-\"bad\";\r\nname.pdf", nil
		},
		verifyFn: func(_ context.Context, aid uuid.UUID, role models.UserRole, eid uuid.UUID, req dto.VerifyTicketRequest, _ *string) (*dto.VerifyTicketResponse, error) {
			require.Equal(t, orgID, aid)
			require.Equal(t, models.RoleOrganizer, role)
			require.Equal(t, eventID, eid)
			cp := sampleTicket
			cp.Status = models.TicketStatusUsed
			return &dto.VerifyTicketResponse{Ticket: cp, CheckedIn: true}, nil
		},
	}

	h := NewTicketHandler(svc)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		if c.GetHeader("X-Test-Role") == "ORGANIZER" {
			c.Set(middleware.ContextKeyUserID, orgID)
			c.Set(middleware.ContextKeyUserRole, models.RoleOrganizer)
		} else {
			c.Set(middleware.ContextKeyUserID, custID)
			c.Set(middleware.ContextKeyUserRole, models.RoleCustomer)
		}
		c.Next()
	})
	r.GET("/api/v1/my-tickets", h.ListMyTickets)
	r.GET("/api/v1/my-tickets/:id", h.GetMyTicket)
	r.GET("/api/v1/my-tickets/:id/download", h.DownloadTicketPDF)
	r.POST("/api/v1/organizer/events/:id/tickets/verify", h.VerifyAndCheckInTicket)

	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, httptest.NewRequest(http.MethodGet, "/api/v1/my-tickets", nil))
	require.Equal(t, http.StatusOK, wList.Code)

	wGet := httptest.NewRecorder()
	r.ServeHTTP(wGet, httptest.NewRequest(http.MethodGet, "/api/v1/my-tickets/"+ticketID.String(), nil))
	require.Equal(t, http.StatusOK, wGet.Code)

	wDL := httptest.NewRecorder()
	r.ServeHTTP(wDL, httptest.NewRequest(http.MethodGet, "/api/v1/my-tickets/"+ticketID.String()+"/download", nil))
	require.Equal(t, http.StatusOK, wDL.Code)
	require.Equal(t, "application/pdf", wDL.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", wDL.Header().Get("X-Content-Type-Options"))
	disp := wDL.Header().Get("Content-Disposition")
	require.Contains(t, disp, "attachment;")
	require.NotContains(t, disp, "\r")
	require.NotContains(t, disp, "\n")
	require.True(t, bytes.HasPrefix(wDL.Body.Bytes(), []byte("%PDF-")))

	wChk := httptest.NewRecorder()
	reqChk := httptest.NewRequest(http.MethodPost, "/api/v1/organizer/events/"+eventID.String()+"/tickets/verify", bytes.NewReader([]byte(`{"qr_payload":"v1.TKT-ABCDEF123456.sig"}`)))
	reqChk.Header.Set("Content-Type", "application/json")
	reqChk.Header.Set("X-Test-Role", "ORGANIZER")
	r.ServeHTTP(wChk, reqChk)
	require.Equal(t, http.StatusOK, wChk.Code)
}
