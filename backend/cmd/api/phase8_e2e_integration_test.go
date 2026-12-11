package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"daftech/backend/internal/dto"
	"daftech/backend/internal/integrations/skypay"
	"daftech/backend/internal/models"
)

func TestPhase8EndpointsAndReportsEndToEnd_PostgreSQL(t *testing.T) {
	router, db, jwtMgr, mockGW := setupPhase7IntegrationEnv(t)

	orgUserID, orgToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-org@daftech.et", models.RoleOrganizer)
	_, custToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-cust@daftech.et", models.RoleCustomer)
	_, adminToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-admin@daftech.et", models.RoleAdmin)

	orgID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Ethio Stage PLC', 'stage@daftech.et', '+251911223300', 'APPROVED')`,
		orgID, orgUserID,
	).Error)

	evID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, organizer_id, name, category, description, start_date, location, capacity, status)
		 VALUES (?, ?, 'Unity Festival', 'FESTIVAL', 'Annual music festival', NOW() + interval '5 days', 'Ghion Grounds', 50, 'APPROVED')`,
		evID, orgID,
	).Error)

	catID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO ticket_categories (id, event_id, name, description, price, currency, total_quantity, is_active)
		 VALUES (?, ?, 'VIP', 'VIP access', 1000.00, 'ETB', 20, TRUE)`,
		catID, evID,
	).Error)

	// 1. Admin creates ORGANIZER commission rule (8.00%)
	commBody, _ := json.Marshal(dto.CreateCommissionRuleRequest{
		ScopeType:   "ORGANIZER",
		OrganizerID: func() *string { s := orgID.String(); return &s }(),
		Rate:        "8.00",
	})
	wRule := p7IntReq(t, router, http.MethodPost, "/api/v1/admin/commission-rules", adminToken, commBody)
	require.Equal(t, http.StatusCreated, wRule.Code)

	// Organizer cannot access admin commission rules -> 403
	wRuleForbidden := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/commission-rules", orgToken, nil)
	require.Equal(t, http.StatusForbidden, wRuleForbidden.Code)

	// 2. Customer reserves -> checks out -> pays -> webhook confirms
	resBody, _ := json.Marshal(dto.CreateReservationRequest{
		EventID: evID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 2}},
	})
	wRes := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations", custToken, resBody)
	require.Equal(t, http.StatusCreated, wRes.Code)
	var resEnv struct{ Data dto.ReservationResponse }
	require.NoError(t, json.Unmarshal(wRes.Body.Bytes(), &resEnv))

	wOrd := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations/"+resEnv.Data.ID.String()+"/checkout", custToken, nil)
	require.Equal(t, http.StatusCreated, wOrd.Code)
	var ordEnv struct{ Data dto.OrderResponse }
	require.NoError(t, json.Unmarshal(wOrd.Body.Bytes(), &ordEnv))

	payBody, _ := json.Marshal(dto.InitiatePaymentRequest{
		OrderID:        ordEnv.Data.ID.String(),
		IdempotencyKey: "p8-e2e-idem-0001",
	})
	wPay := p7IntReq(t, router, http.MethodPost, "/api/v1/payments", custToken, payBody)
	require.Equal(t, http.StatusCreated, wPay.Code)
	var payEnv struct{ Data dto.InitiatePaymentResponse }
	require.NoError(t, json.Unmarshal(wPay.Body.Bytes(), &payEnv))

	cbPayload, _ := json.Marshal(map[string]any{
		"event_id":           "evt-p8-e2e",
		"payment_reference":  payEnv.Data.Payment.PaymentReference,
		"provider_reference": payEnv.Data.Payment.ProviderReference,
		"status":             "SUCCESS",
		"amount":             "2000.00",
		"currency":           "ETB",
	})
	reqCB := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader(cbPayload))
	reqCB.Header.Set("Content-Type", "application/json")
	reqCB.Header.Set(skypay.SkyPaySignatureHeader, mockGW.SignWebhook(cbPayload))
	wCB := httptest.NewRecorder()
	router.ServeHTTP(wCB, reqCB)
	require.Equal(t, http.StatusOK, wCB.Code)

	// 3. Organizer & Admin Dashboards + Admin Payment Monitor
	wOrgDash := p7IntReq(t, router, http.MethodGet, "/api/v1/organizer/dashboard", orgToken, nil)
	require.Equal(t, http.StatusOK, wOrgDash.Code)
	var orgDashEnv struct {
		Data dto.OrganizerDashboardResponse
	}
	require.NoError(t, json.Unmarshal(wOrgDash.Body.Bytes(), &orgDashEnv))
	require.Equal(t, "2000.00", orgDashEnv.Data.Financials.GrossSalesAmount)
	require.Equal(t, "160.00", orgDashEnv.Data.Financials.PlatformCommissionAmount)
	require.Equal(t, "1840.00", orgDashEnv.Data.Financials.NetOrganizerRevenue)

	wAdmDash := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/dashboard", adminToken, nil)
	require.Equal(t, http.StatusOK, wAdmDash.Code)

	wAdmPay := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/payments?status=SUCCESS", adminToken, nil)
	require.Equal(t, http.StatusOK, wAdmPay.Code)

	// 4. Reports JSON + PDF + XLSX + Organizer isolation
	wOrgForbidden := p7IntReq(t, router, http.MethodGet, "/api/v1/organizer/reports/organizers", orgToken, nil)
	require.Equal(t, http.StatusForbidden, wOrgForbidden.Code)

	for _, slug := range []string{"events", "ticket-sales", "transactions", "revenue", "commissions", "ticket-availability", "event-performance"} {
		wRep := p7IntReq(t, router, http.MethodGet, "/api/v1/organizer/reports/"+slug, orgToken, nil)
		require.Equal(t, http.StatusOK, wRep.Code)
	}

	wPDF := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/reports/transactions?format=pdf", adminToken, nil)
	require.Equal(t, http.StatusOK, wPDF.Code)
	require.Equal(t, "application/pdf", wPDF.Header().Get("Content-Type"))
	require.True(t, bytes.HasPrefix(wPDF.Body.Bytes(), []byte("%PDF-")))

	wXLSX := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/reports/organizers?format=xlsx", adminToken, nil)
	require.Equal(t, http.StatusOK, wXLSX.Code)
	require.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", wXLSX.Header().Get("Content-Type"))
	require.True(t, bytes.HasPrefix(wXLSX.Body.Bytes(), []byte("PK")))

	// 5. Audit Logs endpoint
	wAudit := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/audit-logs?entity_type=commission_rule", adminToken, nil)
	require.Equal(t, http.StatusOK, wAudit.Code)
	var auditEnv struct {
		Data       []dto.AuditLogResponse `json:"data"`
		Pagination dto.Pagination         `json:"pagination"`
	}
	require.NoError(t, json.Unmarshal(wAudit.Body.Bytes(), &auditEnv))
	require.GreaterOrEqual(t, auditEnv.Pagination.Total, int64(1))
}
