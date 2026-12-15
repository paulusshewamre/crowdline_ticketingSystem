package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/skypay"
	"crowdline/backend/internal/models"
)

func TestPhase8EndpointsAndReportsEndToEnd_PostgreSQL(t *testing.T) {
	router, db, jwtMgr, mockGW := setupPhase7IntegrationEnv(t)

	orgUserID, orgToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-org-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleOrganizer)
	_, custToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-cust-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleCustomer)
	_, adminToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-http-admin-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleAdmin)

	orgID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Ethio Stage PLC', 'stage@crowdline.et', '+251911223300', 'APPROVED')`,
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
	mockGW.SetSessionOutcome(payEnv.Data.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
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

func TestPhase8CommissionGuardAndSuspendedEventRefund_PostgreSQL(t *testing.T) {
	router, db, jwtMgr, mockGW := setupPhase7IntegrationEnv(t)

	orgUserID, _ := evIntSeedUserAndToken(t, db, jwtMgr, "p8-susp-org-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleOrganizer)
	_, custToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-susp-cust-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleCustomer)
	_, adminToken := evIntSeedUserAndToken(t, db, jwtMgr, "p8-susp-admin-"+uuid.NewString()[:8]+"@crowdline.et", models.RoleAdmin)

	// 1. Deactivating the sole active GLOBAL commission rule returns 409 LAST_ACTIVE_GLOBAL_COMMISSION_RULE
	wListGlobal := p7IntReq(t, router, http.MethodGet, "/api/v1/admin/commission-rules?scope_type=GLOBAL&is_active=true", adminToken, nil)
	require.Equal(t, http.StatusOK, wListGlobal.Code)
	var listGlobalEnv struct {
		Data []dto.CommissionRuleResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wListGlobal.Body.Bytes(), &listGlobalEnv))
	require.Len(t, listGlobalEnv.Data, 1)

	deactBody, _ := json.Marshal(map[string]any{"is_active": false})
	wDeactGlobal := p7IntReq(t, router, http.MethodPatch, "/api/v1/admin/commission-rules/"+listGlobalEnv.Data[0].ID.String(), adminToken, deactBody)
	require.Equal(t, http.StatusConflict, wDeactGlobal.Code)
	var errEnv struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(wDeactGlobal.Body.Bytes(), &errEnv))
	require.Equal(t, "LAST_ACTIVE_GLOBAL_COMMISSION_RULE", errEnv.Error.Code)

	// 2. Seed organizer + approved event + ticket category
	orgID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO organizer_profiles (id, user_id, organization_name, contact_email, contact_phone, approval_status)
		 VALUES (?, ?, 'Abay Live PLC', 'abay@crowdline.et', '+251911224400', 'APPROVED')`,
		orgID, orgUserID,
	).Error)

	evID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, organizer_id, name, category, description, start_date, location, capacity, status)
		 VALUES (?, ?, 'Abay Concert', 'CONCERT', 'Live concert', NOW() + interval '7 days', 'Millennium Hall', 40, 'APPROVED')`,
		evID, orgID,
	).Error)

	catID := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO ticket_categories (id, event_id, name, description, price, currency, total_quantity, is_active)
		 VALUES (?, ?, 'Regular', 'Standard pass', 500.00, 'ETB', 20, TRUE)`,
		catID, evID,
	).Error)

	// Order A: confirmed + ticket issued before event suspension
	resBodyA, _ := json.Marshal(dto.CreateReservationRequest{
		EventID: evID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 1}},
	})
	wResA := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations", custToken, resBodyA)
	require.Equal(t, http.StatusCreated, wResA.Code)
	var resEnvA struct{ Data dto.ReservationResponse }
	require.NoError(t, json.Unmarshal(wResA.Body.Bytes(), &resEnvA))

	wOrdA := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations/"+resEnvA.Data.ID.String()+"/checkout", custToken, nil)
	require.Equal(t, http.StatusCreated, wOrdA.Code)
	var ordEnvA struct{ Data dto.OrderResponse }
	require.NoError(t, json.Unmarshal(wOrdA.Body.Bytes(), &ordEnvA))

	payBodyA, _ := json.Marshal(dto.InitiatePaymentRequest{
		OrderID:        ordEnvA.Data.ID.String(),
		IdempotencyKey: "p8-susp-idem-a",
	})
	wPayA := p7IntReq(t, router, http.MethodPost, "/api/v1/payments", custToken, payBodyA)
	require.Equal(t, http.StatusCreated, wPayA.Code)
	var payEnvA struct{ Data dto.InitiatePaymentResponse }
	require.NoError(t, json.Unmarshal(wPayA.Body.Bytes(), &payEnvA))

	mockGW.SetSessionOutcome(payEnvA.Data.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
	cbA, _ := json.Marshal(map[string]any{
		"event_id":           "evt-p8-susp-a",
		"payment_reference":  payEnvA.Data.Payment.PaymentReference,
		"provider_reference": payEnvA.Data.Payment.ProviderReference,
		"status":             "SUCCESS",
		"amount":             "500.00",
		"currency":           "ETB",
	})
	reqCBA := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader(cbA))
	reqCBA.Header.Set("Content-Type", "application/json")
	reqCBA.Header.Set(skypay.SkyPaySignatureHeader, mockGW.SignWebhook(cbA))
	wCBA := httptest.NewRecorder()
	router.ServeHTTP(wCBA, reqCBA)
	require.Equal(t, http.StatusOK, wCBA.Code)

	// Order B: initiated payment remains PENDING before suspension
	resBodyB, _ := json.Marshal(dto.CreateReservationRequest{
		EventID: evID.String(),
		Items:   []dto.CreateReservationItemRequest{{TicketCategoryID: catID.String(), Quantity: 1}},
	})
	wResB := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations", custToken, resBodyB)
	require.Equal(t, http.StatusCreated, wResB.Code)
	var resEnvB struct{ Data dto.ReservationResponse }
	require.NoError(t, json.Unmarshal(wResB.Body.Bytes(), &resEnvB))

	wOrdB := p7IntReq(t, router, http.MethodPost, "/api/v1/reservations/"+resEnvB.Data.ID.String()+"/checkout", custToken, nil)
	require.Equal(t, http.StatusCreated, wOrdB.Code)
	var ordEnvB struct{ Data dto.OrderResponse }
	require.NoError(t, json.Unmarshal(wOrdB.Body.Bytes(), &ordEnvB))

	payBodyB, _ := json.Marshal(dto.InitiatePaymentRequest{
		OrderID:        ordEnvB.Data.ID.String(),
		IdempotencyKey: "p8-susp-idem-b",
	})
	wPayB := p7IntReq(t, router, http.MethodPost, "/api/v1/payments", custToken, payBodyB)
	require.Equal(t, http.StatusCreated, wPayB.Code)
	var payEnvB struct{ Data dto.InitiatePaymentResponse }
	require.NoError(t, json.Unmarshal(wPayB.Body.Bytes(), &payEnvB))

	// 3. Admin suspends event
	suspBody, _ := json.Marshal(dto.SuspendEventRequest{Reason: "Safety compliance inspection"})
	wSusp := p7IntReq(t, router, http.MethodPatch, "/api/v1/admin/events/"+evID.String()+"/suspend", adminToken, suspBody)
	require.Equal(t, http.StatusOK, wSusp.Code)

	// 4. Late SUCCESS webhook on Order B arrives after suspension -> Order B becomes REFUND_REQUIRED with 0 tickets
	mockGW.SetSessionOutcome(payEnvB.Data.Payment.PaymentReference, skypay.ProviderStatusSuccess, "")
	cbB, _ := json.Marshal(map[string]any{
		"event_id":           "evt-p8-susp-b",
		"payment_reference":  payEnvB.Data.Payment.PaymentReference,
		"provider_reference": payEnvB.Data.Payment.ProviderReference,
		"status":             "SUCCESS",
		"amount":             "500.00",
		"currency":           "ETB",
	})
	reqCBB := httptest.NewRequest(http.MethodPost, "/api/v1/payments/skypay/callback", bytes.NewReader(cbB))
	reqCBB.Header.Set("Content-Type", "application/json")
	reqCBB.Header.Set(skypay.SkyPaySignatureHeader, mockGW.SignWebhook(cbB))
	wCBB := httptest.NewRecorder()
	router.ServeHTTP(wCBB, reqCBB)
	require.Equal(t, http.StatusOK, wCBB.Code)

	wVerB := p7IntReq(t, router, http.MethodPost, "/api/v1/payments/"+payEnvB.Data.Payment.ID.String()+"/verify", custToken, nil)
	require.Equal(t, http.StatusOK, wVerB.Code)
	var verRespB struct {
		Data dto.PaymentVerifyResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wVerB.Body.Bytes(), &verRespB))
	require.Equal(t, models.OrderStatusRefundRequired, verRespB.Data.OrderStatus)
	require.True(t, verRespB.Data.RefundRequired)

	var statusB string
	require.NoError(t, db.Raw(`SELECT status FROM orders WHERE id = ?`, ordEnvB.Data.ID).Scan(&statusB).Error)
	require.Equal(t, string(models.OrderStatusRefundRequired), statusB)

	var ordBTickets int64
	require.NoError(t, db.Raw(
		`SELECT COUNT(*) FROM tickets t JOIN order_items oi ON oi.id = t.order_item_id WHERE oi.order_id = ?`,
		ordEnvB.Data.ID,
	).Scan(&ordBTickets).Error)
	require.Equal(t, int64(0), ordBTickets)

	// 5. After suspension, Order A stays CONFIRMED with a SUSPENDED ticket; resolve-refund rejects CONFIRMED (409)
	var suspendedTicketStatusA string
	require.NoError(t, db.Raw(
		`SELECT t.status FROM tickets t JOIN order_items oi ON oi.id = t.order_item_id WHERE oi.order_id = ? LIMIT 1`,
		ordEnvA.Data.ID,
	).Scan(&suspendedTicketStatusA).Error)
	require.Equal(t, string(models.TicketStatusSuspended), suspendedTicketStatusA)

	resBodyConflict, _ := json.Marshal(dto.ResolveRefundRequest{
		ResolutionNotes: "Premature refund attempt",
	})
	wConflict := p7IntReq(t, router, http.MethodPost, "/api/v1/admin/orders/"+ordEnvA.Data.ID.String()+"/resolve-refund", adminToken, resBodyConflict)
	require.Equal(t, http.StatusConflict, wConflict.Code)

	// 6. Admin resolves Order B (late SUCCESS -> REFUND_REQUIRED -> REFUNDED)
	resBodyB2, _ := json.Marshal(dto.ResolveRefundRequest{
		ResolutionNotes: "Manual bank transfer refund settled for late callback",
	})
	wResRefB := p7IntReq(t, router, http.MethodPost, "/api/v1/admin/orders/"+ordEnvB.Data.ID.String()+"/resolve-refund", adminToken, resBodyB2)
	require.Equal(t, http.StatusOK, wResRefB.Code)
	var ordResolvedB struct {
		Data dto.OrderResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wResRefB.Body.Bytes(), &ordResolvedB))
	require.Equal(t, models.OrderStatusRefunded, ordResolvedB.Data.Status)

	// 7. Flag Order A as REFUND_REQUIRED and resolve -> REFUNDED + SUSPENDED ticket becomes CANCELLED
	require.NoError(t, db.Exec(`UPDATE orders SET status = 'REFUND_REQUIRED' WHERE id = ?`, ordEnvA.Data.ID).Error)
	resBodyA2, _ := json.Marshal(dto.ResolveRefundRequest{
		ResolutionNotes: "Manual bank transfer refund settled for suspended event ticket",
	})
	wResRefA := p7IntReq(t, router, http.MethodPost, "/api/v1/admin/orders/"+ordEnvA.Data.ID.String()+"/resolve-refund", adminToken, resBodyA2)
	require.Equal(t, http.StatusOK, wResRefA.Code)
	var ordResolvedA struct {
		Data dto.OrderResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wResRefA.Body.Bytes(), &ordResolvedA))
	require.Equal(t, models.OrderStatusRefunded, ordResolvedA.Data.Status)

	var ticketStatusA string
	require.NoError(t, db.Raw(
		`SELECT t.status FROM tickets t JOIN order_items oi ON oi.id = t.order_item_id WHERE oi.order_id = ? LIMIT 1`,
		ordEnvA.Data.ID,
	).Scan(&ticketStatusA).Error)
	require.Equal(t, string(models.TicketStatusCancelled), ticketStatusA)
}
