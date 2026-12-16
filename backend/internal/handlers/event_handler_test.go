package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/services"
)

// Compile-time check that *services.EventService satisfies handlers.EventService.
var _ EventService = (*services.EventService)(nil)

type stubEventService struct {
	createEventFn          func(ctx context.Context, userID uuid.UUID, req dto.CreateEventRequest, ip string) (dto.OrganizerEventResponse, error)
	listOrganizerEventsFn  func(ctx context.Context, userID uuid.UUID, q dto.OrganizerEventsQuery) ([]dto.OrganizerEventResponse, dto.Pagination, error)
	getOrganizerEventFn    func(ctx context.Context, userID, eventID uuid.UUID) (dto.OrganizerEventResponse, error)
	updateEventFn          func(ctx context.Context, userID, eventID uuid.UUID, req dto.UpdateEventRequest, ip string) (dto.OrganizerEventResponse, error)
	submitEventFn          func(ctx context.Context, userID, eventID uuid.UUID, ip string) (dto.OrganizerEventResponse, error)
	createCatFn            func(ctx context.Context, userID, eventID uuid.UUID, req dto.CreateTicketCategoryRequest, ip string) (dto.TicketCategoryResponse, error)
	updateCatFn            func(ctx context.Context, userID, eventID, catID uuid.UUID, req dto.UpdateTicketCategoryRequest, ip string) (dto.TicketCategoryResponse, error)
	deleteCatFn            func(ctx context.Context, userID, eventID, catID uuid.UUID, ip string) error
	uploadDocFn            func(ctx context.Context, userID, eventID uuid.UUID, docType, fileName string, r io.Reader, size int64, ip string) (dto.EventDocumentResponse, error)
	downloadDocFn          func(ctx context.Context, callerID uuid.UUID, role models.UserRole, eventID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	deleteDocFn            func(ctx context.Context, userID, eventID, docID uuid.UUID, ip string) error
	uploadImgFn            func(ctx context.Context, userID, eventID uuid.UUID, fileName string, r io.Reader, size int64, isPrimary bool, ip string) (dto.EventImageResponse, error)
	setPrimaryImgFn        func(ctx context.Context, userID, eventID, imgID uuid.UUID, ip string) (dto.EventImageResponse, error)
	deleteImgFn            func(ctx context.Context, userID, eventID, imgID uuid.UUID, ip string) error
	openImgFn              func(ctx context.Context, callerID uuid.UUID, role models.UserRole, eventID, imgID uuid.UUID) (dto.DocumentDownloadResult, error)
	adminListEventsFn      func(ctx context.Context, adminID uuid.UUID, q dto.AdminEventsQuery) ([]dto.AdminEventResponse, dto.Pagination, error)
	adminGetEventFn        func(ctx context.Context, adminID, eventID uuid.UUID) (dto.AdminEventResponse, error)
	adminApproveFn         func(ctx context.Context, adminID, eventID uuid.UUID, comments *string, ip string) (dto.AdminEventResponse, error)
	adminRequestChangesFn  func(ctx context.Context, adminID, eventID uuid.UUID, comments string, ip string) (dto.AdminEventResponse, error)
	adminRejectFn          func(ctx context.Context, adminID, eventID uuid.UUID, reason string, ip string) (dto.AdminEventResponse, error)
	adminSuspendFn         func(ctx context.Context, adminID, eventID uuid.UUID, reason string, ip string) (dto.AdminEventResponse, error)
	adminUnsuspendFn       func(ctx context.Context, adminID, eventID uuid.UUID, comments *string, ip string) (dto.AdminEventResponse, error)
	listPublicEventsFn     func(ctx context.Context, q dto.PublicEventsQuery) ([]dto.PublicEventSummaryResponse, dto.Pagination, error)
	getPublicEventFn       func(ctx context.Context, eventID uuid.UUID) (dto.PublicEventDetailResponse, error)
	listPublicCategoriesFn func(ctx context.Context, eventID uuid.UUID) ([]dto.TicketCategoryResponse, error)
}

func (s *stubEventService) CreateEvent(ctx context.Context, userID uuid.UUID, req dto.CreateEventRequest, ip string) (dto.OrganizerEventResponse, error) {
	if s.createEventFn == nil {
		return dto.OrganizerEventResponse{}, errors.New("unexpected CreateEvent call")
	}
	return s.createEventFn(ctx, userID, req, ip)
}

func (s *stubEventService) ListOrganizerEvents(ctx context.Context, userID uuid.UUID, q dto.OrganizerEventsQuery) ([]dto.OrganizerEventResponse, dto.Pagination, error) {
	if s.listOrganizerEventsFn == nil {
		return nil, dto.Pagination{}, errors.New("unexpected ListOrganizerEvents call")
	}
	return s.listOrganizerEventsFn(ctx, userID, q)
}

func (s *stubEventService) GetOrganizerEvent(ctx context.Context, userID, eventID uuid.UUID) (dto.OrganizerEventResponse, error) {
	if s.getOrganizerEventFn == nil {
		return dto.OrganizerEventResponse{}, errors.New("unexpected GetOrganizerEvent call")
	}
	return s.getOrganizerEventFn(ctx, userID, eventID)
}

func (s *stubEventService) UpdateEvent(ctx context.Context, userID, eventID uuid.UUID, req dto.UpdateEventRequest, ip string) (dto.OrganizerEventResponse, error) {
	if s.updateEventFn == nil {
		return dto.OrganizerEventResponse{}, errors.New("unexpected UpdateEvent call")
	}
	return s.updateEventFn(ctx, userID, eventID, req, ip)
}

func (s *stubEventService) SubmitEventForReview(ctx context.Context, userID, eventID uuid.UUID, ip string) (dto.OrganizerEventResponse, error) {
	if s.submitEventFn == nil {
		return dto.OrganizerEventResponse{}, errors.New("unexpected SubmitEventForReview call")
	}
	return s.submitEventFn(ctx, userID, eventID, ip)
}

func (s *stubEventService) CreateTicketCategory(ctx context.Context, userID, eventID uuid.UUID, req dto.CreateTicketCategoryRequest, ip string) (dto.TicketCategoryResponse, error) {
	if s.createCatFn == nil {
		return dto.TicketCategoryResponse{}, errors.New("unexpected CreateTicketCategory call")
	}
	return s.createCatFn(ctx, userID, eventID, req, ip)
}

func (s *stubEventService) UpdateTicketCategory(ctx context.Context, userID, eventID, catID uuid.UUID, req dto.UpdateTicketCategoryRequest, ip string) (dto.TicketCategoryResponse, error) {
	if s.updateCatFn == nil {
		return dto.TicketCategoryResponse{}, errors.New("unexpected UpdateTicketCategory call")
	}
	return s.updateCatFn(ctx, userID, eventID, catID, req, ip)
}

func (s *stubEventService) DeleteTicketCategory(ctx context.Context, userID, eventID, catID uuid.UUID, ip string) error {
	if s.deleteCatFn == nil {
		return errors.New("unexpected DeleteTicketCategory call")
	}
	return s.deleteCatFn(ctx, userID, eventID, catID, ip)
}

func (s *stubEventService) UploadEventDocument(ctx context.Context, userID, eventID uuid.UUID, docType, fileName string, r io.Reader, size int64, ip string) (dto.EventDocumentResponse, error) {
	if s.uploadDocFn == nil {
		return dto.EventDocumentResponse{}, errors.New("unexpected UploadEventDocument call")
	}
	return s.uploadDocFn(ctx, userID, eventID, docType, fileName, r, size, ip)
}

func (s *stubEventService) DownloadEventDocument(ctx context.Context, callerID uuid.UUID, role models.UserRole, eventID, docID uuid.UUID) (dto.DocumentDownloadResult, error) {
	if s.downloadDocFn == nil {
		return dto.DocumentDownloadResult{}, errors.New("unexpected DownloadEventDocument call")
	}
	return s.downloadDocFn(ctx, callerID, role, eventID, docID)
}

func (s *stubEventService) DeleteEventDocument(ctx context.Context, userID, eventID, docID uuid.UUID, ip string) error {
	if s.deleteDocFn == nil {
		return errors.New("unexpected DeleteEventDocument call")
	}
	return s.deleteDocFn(ctx, userID, eventID, docID, ip)
}

func (s *stubEventService) UploadEventImage(ctx context.Context, userID, eventID uuid.UUID, fileName string, r io.Reader, size int64, isPrimary bool, ip string) (dto.EventImageResponse, error) {
	if s.uploadImgFn == nil {
		return dto.EventImageResponse{}, errors.New("unexpected UploadEventImage call")
	}
	return s.uploadImgFn(ctx, userID, eventID, fileName, r, size, isPrimary, ip)
}

func (s *stubEventService) SetPrimaryEventImage(ctx context.Context, userID, eventID, imgID uuid.UUID, ip string) (dto.EventImageResponse, error) {
	if s.setPrimaryImgFn == nil {
		return dto.EventImageResponse{}, errors.New("unexpected SetPrimaryEventImage call")
	}
	return s.setPrimaryImgFn(ctx, userID, eventID, imgID, ip)
}

func (s *stubEventService) DeleteEventImage(ctx context.Context, userID, eventID, imgID uuid.UUID, ip string) error {
	if s.deleteImgFn == nil {
		return errors.New("unexpected DeleteEventImage call")
	}
	return s.deleteImgFn(ctx, userID, eventID, imgID, ip)
}

func (s *stubEventService) OpenEventImage(ctx context.Context, callerID uuid.UUID, role models.UserRole, eventID, imgID uuid.UUID) (dto.DocumentDownloadResult, error) {
	if s.openImgFn == nil {
		return dto.DocumentDownloadResult{}, errors.New("unexpected OpenEventImage call")
	}
	return s.openImgFn(ctx, callerID, role, eventID, imgID)
}

func (s *stubEventService) AdminListEvents(ctx context.Context, adminID uuid.UUID, q dto.AdminEventsQuery) ([]dto.AdminEventResponse, dto.Pagination, error) {
	if s.adminListEventsFn == nil {
		return nil, dto.Pagination{}, errors.New("unexpected AdminListEvents call")
	}
	return s.adminListEventsFn(ctx, adminID, q)
}

func (s *stubEventService) AdminGetEvent(ctx context.Context, adminID, eventID uuid.UUID) (dto.AdminEventResponse, error) {
	if s.adminGetEventFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminGetEvent call")
	}
	return s.adminGetEventFn(ctx, adminID, eventID)
}

func (s *stubEventService) AdminApproveEvent(ctx context.Context, adminID, eventID uuid.UUID, comments *string, ip string) (dto.AdminEventResponse, error) {
	if s.adminApproveFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminApproveEvent call")
	}
	return s.adminApproveFn(ctx, adminID, eventID, comments, ip)
}

func (s *stubEventService) AdminRequestEventChanges(ctx context.Context, adminID, eventID uuid.UUID, comments string, ip string) (dto.AdminEventResponse, error) {
	if s.adminRequestChangesFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminRequestEventChanges call")
	}
	return s.adminRequestChangesFn(ctx, adminID, eventID, comments, ip)
}

func (s *stubEventService) AdminRejectEvent(ctx context.Context, adminID, eventID uuid.UUID, reason string, ip string) (dto.AdminEventResponse, error) {
	if s.adminRejectFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminRejectEvent call")
	}
	return s.adminRejectFn(ctx, adminID, eventID, reason, ip)
}

func (s *stubEventService) AdminSuspendEvent(ctx context.Context, adminID, eventID uuid.UUID, reason string, ip string) (dto.AdminEventResponse, error) {
	if s.adminSuspendFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminSuspendEvent call")
	}
	return s.adminSuspendFn(ctx, adminID, eventID, reason, ip)
}

func (s *stubEventService) AdminUnsuspendEvent(ctx context.Context, adminID, eventID uuid.UUID, comments *string, ip string) (dto.AdminEventResponse, error) {
	if s.adminUnsuspendFn == nil {
		return dto.AdminEventResponse{}, errors.New("unexpected AdminUnsuspendEvent call")
	}
	return s.adminUnsuspendFn(ctx, adminID, eventID, comments, ip)
}

func (s *stubEventService) ListPublicEvents(ctx context.Context, q dto.PublicEventsQuery) ([]dto.PublicEventSummaryResponse, dto.Pagination, error) {
	if s.listPublicEventsFn == nil {
		return nil, dto.Pagination{}, errors.New("unexpected ListPublicEvents call")
	}
	return s.listPublicEventsFn(ctx, q)
}

func (s *stubEventService) GetPublicEvent(ctx context.Context, eventID uuid.UUID) (dto.PublicEventDetailResponse, error) {
	if s.getPublicEventFn == nil {
		return dto.PublicEventDetailResponse{}, errors.New("unexpected GetPublicEvent call")
	}
	return s.getPublicEventFn(ctx, eventID)
}

func (s *stubEventService) ListPublicEventTicketCategories(ctx context.Context, eventID uuid.UUID) ([]dto.TicketCategoryResponse, error) {
	if s.listPublicCategoriesFn == nil {
		return nil, errors.New("unexpected ListPublicEventTicketCategories call")
	}
	return s.listPublicCategoriesFn(ctx, eventID)
}

func injectAuthContext(userID uuid.UUID, role models.UserRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, userID)
		c.Set(middleware.ContextKeyUserRole, role)
		c.Next()
	}
}

func TestEventHandler_MediaDocumentsCategoriesAndModeration(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	storageSvc, err := storage.NewLocalStorageService(t.TempDir())
	require.NoError(t, err)

	orgUserID := uuid.New()
	adminID := uuid.New()
	eventID := uuid.New()
	imgID := uuid.New()
	docID := uuid.New()

	imgBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}
	_, err = storageSvc.Save(context.Background(), "events/test/banner.png", bytes.NewReader(imgBytes))
	require.NoError(t, err)

	pdfBytes := []byte("%PDF-1.7\n1 0 obj<<>>endobj\n")
	_, err = storageSvc.Save(context.Background(), "events/test/permit.pdf", bytes.NewReader(pdfBytes))
	require.NoError(t, err)

	stubSvc := &stubEventService{
		uploadImgFn: func(_ context.Context, gotUserID, gotEventID uuid.UUID, fileName string, r io.Reader, _ int64, isPrimary bool, _ string) (dto.EventImageResponse, error) {
			require.Equal(t, orgUserID, gotUserID)
			require.Equal(t, eventID, gotEventID)
			require.True(t, isPrimary)
			_, _ = io.ReadAll(r)
			return dto.EventImageResponse{
				ID:        imgID,
				EventID:   eventID,
				FileName:  fileName,
				MimeType:  "image/png",
				FileSize:  int64(len(imgBytes)),
				IsPrimary: true,
				URL:       dto.BuildEventImageURL(eventID, imgID),
			}, nil
		},
		openImgFn: func(_ context.Context, _ uuid.UUID, _ models.UserRole, gotEventID, gotImgID uuid.UUID) (dto.DocumentDownloadResult, error) {
			require.Equal(t, eventID, gotEventID)
			require.Equal(t, imgID, gotImgID)
			return dto.DocumentDownloadResult{
				FileName:   "banner.png",
				MimeType:   "image/png",
				FileSize:   int64(len(imgBytes)),
				StorageKey: "events/test/banner.png",
			}, nil
		},
		downloadDocFn: func(_ context.Context, gotCaller uuid.UUID, gotRole models.UserRole, gotEventID, gotDocID uuid.UUID) (dto.DocumentDownloadResult, error) {
			require.Equal(t, adminID, gotCaller)
			require.Equal(t, models.RoleAdmin, gotRole)
			require.Equal(t, eventID, gotEventID)
			require.Equal(t, docID, gotDocID)
			return dto.DocumentDownloadResult{
				FileName:   "permit.pdf",
				MimeType:   "application/pdf",
				FileSize:   int64(len(pdfBytes)),
				StorageKey: "events/test/permit.pdf",
			}, nil
		},
		createCatFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID, req dto.CreateTicketCategoryRequest, _ string) (dto.TicketCategoryResponse, error) {
			return dto.TicketCategoryResponse{
				ID:                uuid.New(),
				EventID:           eventID,
				Name:              req.Name,
				Description:       req.Description,
				Price:             req.Price.String(),
				Currency:          "ETB",
				TotalQuantity:     req.TotalQuantity,
				AvailableQuantity: req.TotalQuantity,
				IsActive:          true,
			}, nil
		},
		adminSuspendFn: func(_ context.Context, gotAdminID, gotEventID uuid.UUID, reason string, _ string) (dto.AdminEventResponse, error) {
			require.Equal(t, adminID, gotAdminID)
			require.Equal(t, eventID, gotEventID)
			require.Equal(t, "Safety audit", reason)
			return dto.AdminEventResponse{
				OrganizerEventResponse: dto.OrganizerEventResponse{
					ID:               eventID,
					Status:           models.EventStatusSuspended,
					SuspensionReason: &reason,
				},
			}, nil
		},
	}

	h := NewEventHandler(stubSvc, storageSvc)

	r := gin.New()
	r.POST("/api/v1/events/:id/images", injectAuthContext(orgUserID, models.RoleOrganizer), h.UploadEventImage)
	r.GET("/api/v1/events/:id/images/:imgId", h.GetEventImage)
	r.GET("/api/v1/events/:id/documents/:docId", injectAuthContext(adminID, models.RoleAdmin), h.DownloadEventDocument)
	r.POST("/api/v1/events/:id/ticket-categories", injectAuthContext(orgUserID, models.RoleOrganizer), h.CreateTicketCategory)
	r.PATCH("/api/v1/admin/events/:id/suspend", injectAuthContext(adminID, models.RoleAdmin), h.AdminSuspendEvent)

	// 1. Multipart image upload with is_primary=true
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("is_primary", "true"))
	part, err := writer.CreateFormFile("file", "banner.png")
	require.NoError(t, err)
	_, err = part.Write(imgBytes)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/images", &body)
	upReq.Header.Set("Content-Type", writer.FormDataContentType())
	upW := httptest.NewRecorder()
	r.ServeHTTP(upW, upReq)
	require.Equal(t, http.StatusCreated, upW.Code)

	// 2. Inline image streaming sets nosniff and inline Content-Disposition
	imgReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/images/"+imgID.String(), nil)
	imgW := httptest.NewRecorder()
	r.ServeHTTP(imgW, imgReq)
	require.Equal(t, http.StatusOK, imgW.Code)
	require.Equal(t, "nosniff", imgW.Header().Get("X-Content-Type-Options"))
	require.Contains(t, imgW.Header().Get("Content-Disposition"), "inline;")
	require.Equal(t, imgBytes, imgW.Body.Bytes())

	// 3. Binary document download sets attachment Content-Disposition and no-store
	docReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/documents/"+docID.String(), nil)
	docW := httptest.NewRecorder()
	r.ServeHTTP(docW, docReq)
	require.Equal(t, http.StatusOK, docW.Code)
	require.Equal(t, "nosniff", docW.Header().Get("X-Content-Type-Options"))
	require.Contains(t, docW.Header().Get("Content-Disposition"), "attachment;")
	require.Contains(t, docW.Header().Get("Cache-Control"), "no-store")
	require.Equal(t, pdfBytes, docW.Body.Bytes())

	// 4. Ticket category creation formats price cleanly
	catPayload := bytes.NewBufferString(`{"name":"VIP","description":"Lounge pass","price":1500,"total_quantity":50}`)
	catReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/ticket-categories", catPayload)
	catReq.Header.Set("Content-Type", "application/json")
	catW := httptest.NewRecorder()
	r.ServeHTTP(catW, catReq)
	require.Equal(t, http.StatusCreated, catW.Code)

	var catResp struct {
		Data dto.TicketCategoryResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(catW.Body.Bytes(), &catResp))
	require.Equal(t, "1500.00", catResp.Data.Price)
	require.Equal(t, time.Time{}, time.Time{})

	// 5. Admin suspend enforces required reason (400 when missing, 200 when provided)
	badSuspReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/suspend", bytes.NewBufferString(`{}`))
	badSuspReq.Header.Set("Content-Type", "application/json")
	badSuspW := httptest.NewRecorder()
	r.ServeHTTP(badSuspW, badSuspReq)
	require.Equal(t, http.StatusBadRequest, badSuspW.Code)

	goodSuspReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/events/"+eventID.String()+"/suspend", bytes.NewBufferString(`{"reason":"Safety audit"}`))
	goodSuspReq.Header.Set("Content-Type", "application/json")
	goodSuspW := httptest.NewRecorder()
	r.ServeHTTP(goodSuspW, goodSuspReq)
	require.Equal(t, http.StatusOK, goodSuspW.Code)

	// 6. Ticket category rejects omitted price (400) while allowing free price=0 (201)
	missingPriceReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/ticket-categories", bytes.NewBufferString(`{"name":"Free","description":"Free admission","total_quantity":10}`))
	missingPriceReq.Header.Set("Content-Type", "application/json")
	missingPriceW := httptest.NewRecorder()
	r.ServeHTTP(missingPriceW, missingPriceReq)
	require.Equal(t, http.StatusBadRequest, missingPriceW.Code)

	freeCatReq := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+eventID.String()+"/ticket-categories", bytes.NewBufferString(`{"name":"Free","description":"Free admission","price":0,"total_quantity":10}`))
	freeCatReq.Header.Set("Content-Type", "application/json")
	freeCatW := httptest.NewRecorder()
	r.ServeHTTP(freeCatW, freeCatReq)
	require.Equal(t, http.StatusCreated, freeCatW.Code)

	var freeCatResp struct {
		Data dto.TicketCategoryResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(freeCatW.Body.Bytes(), &freeCatResp))
	require.Equal(t, "0.00", freeCatResp.Data.Price)
}

type stubPublicURLStorage struct {
	storage.StorageService
	publicURLs map[string]string
}

func (s *stubPublicURLStorage) PublicURL(key string) (string, bool) {
	u, ok := s.publicURLs[key]
	return u, ok
}

func TestEventHandler_PublicVsPrivateImageAndDocumentDelivery(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	localStore, err := storage.NewLocalStorageService(t.TempDir())
	require.NoError(t, err)

	eventID := uuid.New()
	publicImgID := uuid.New()
	draftImgID := uuid.New()
	docID := uuid.New()
	adminID := uuid.New()

	publicKey := "events/" + eventID.String() + "/images/public.png"
	draftKey := "events/" + eventID.String() + "/images/draft.png"
	docKey := "events/" + eventID.String() + "/documents/permit.pdf"

	imgBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}
	pdfBytes := []byte("%PDF-1.7\n1 0 obj<<>>endobj\n")

	_, err = localStore.Save(context.Background(), publicKey, bytes.NewReader(imgBytes))
	require.NoError(t, err)
	_, err = localStore.Save(context.Background(), draftKey, bytes.NewReader(imgBytes))
	require.NoError(t, err)
	_, err = localStore.Save(context.Background(), docKey, bytes.NewReader(pdfBytes))
	require.NoError(t, err)

	storeWithCDN := &stubPublicURLStorage{
		StorageService: localStore,
		publicURLs: map[string]string{
			publicKey: "https://media.daftech.et/" + publicKey,
			draftKey:  "https://media.daftech.et/" + draftKey,
		},
	}

	stubSvc := &stubEventService{
		openImgFn: func(_ context.Context, _ uuid.UUID, _ models.UserRole, _, imgID uuid.UUID) (dto.DocumentDownloadResult, error) {
			if imgID == publicImgID {
				return dto.DocumentDownloadResult{
					FileName:   "public.png",
					MimeType:   "image/png",
					FileSize:   int64(len(imgBytes)),
					StorageKey: publicKey,
					IsPublic:   true,
				}, nil
			}
			return dto.DocumentDownloadResult{
				FileName:   "draft.png",
				MimeType:   "image/png",
				FileSize:   int64(len(imgBytes)),
				StorageKey: draftKey,
				IsPublic:   false,
			}, nil
		},
		downloadDocFn: func(_ context.Context, _ uuid.UUID, _ models.UserRole, _, _ uuid.UUID) (dto.DocumentDownloadResult, error) {
			return dto.DocumentDownloadResult{
				FileName:   "permit.pdf",
				MimeType:   "application/pdf",
				FileSize:   int64(len(pdfBytes)),
				StorageKey: docKey,
				IsPublic:   false,
			}, nil
		},
	}

	h := NewEventHandler(stubSvc, storeWithCDN)
	r := gin.New()
	r.GET("/api/v1/events/:id/images/:imgId", h.GetEventImage)
	r.GET("/api/v1/events/:id/documents/:docId", injectAuthContext(adminID, models.RoleAdmin), h.DownloadEventDocument)

	// 1. Approved public event image redirects to R2_PUBLIC_BASE_URL CDN
	pubReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/images/"+publicImgID.String(), nil)
	pubW := httptest.NewRecorder()
	r.ServeHTTP(pubW, pubReq)
	require.Equal(t, http.StatusTemporaryRedirect, pubW.Code)
	require.Equal(t, "https://media.daftech.et/"+publicKey, pubW.Header().Get("Location"))
	require.Contains(t, pubW.Header().Get("Cache-Control"), "public")

	// 2. Unapproved draft image NEVER redirects to CDN and streams privately
	draftReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/images/"+draftImgID.String(), nil)
	draftW := httptest.NewRecorder()
	r.ServeHTTP(draftW, draftReq)
	require.Equal(t, http.StatusOK, draftW.Code)
	require.Contains(t, draftW.Header().Get("Cache-Control"), "private")
	require.Equal(t, imgBytes, draftW.Body.Bytes())

	// 3. Private legal permit document NEVER redirects and streams with no-store
	docReq := httptest.NewRequest(http.MethodGet, "/api/v1/events/"+eventID.String()+"/documents/"+docID.String(), nil)
	docW := httptest.NewRecorder()
	r.ServeHTTP(docW, docReq)
	require.Equal(t, http.StatusOK, docW.Code)
	require.Contains(t, docW.Header().Get("Cache-Control"), "no-store")
	require.Equal(t, pdfBytes, docW.Body.Bytes())
}
