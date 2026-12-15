package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/middleware"
	"crowdline/backend/internal/models"
)

type stubOrganizerService struct {
	createProfileFn         func(ctx context.Context, userID uuid.UUID, req dto.CreateOrganizerProfileRequest, ip string) (dto.OrganizerProfileResponse, error)
	getMyProfileFn          func(ctx context.Context, userID uuid.UUID) (dto.OrganizerProfileResponse, error)
	updateMyProfileFn       func(ctx context.Context, userID uuid.UUID, req dto.UpdateOrganizerProfileRequest, ip string) (dto.OrganizerProfileResponse, error)
	uploadDocumentFn        func(ctx context.Context, userID uuid.UUID, docType, fileName string, r io.Reader, size int64, ip string) (dto.OrganizerDocumentResponse, error)
	downloadMyDocumentFn    func(ctx context.Context, userID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	deleteMyDocumentFn      func(ctx context.Context, userID, docID uuid.UUID, ip string) error
	adminListOrganizersFn   func(ctx context.Context, q dto.AdminOrganizersQuery) ([]dto.OrganizerProfileResponse, dto.Pagination, error)
	adminGetOrganizerFn     func(ctx context.Context, id uuid.UUID) (dto.OrganizerProfileResponse, error)
	adminDownloadDocumentFn func(ctx context.Context, orgID, docID uuid.UUID) (dto.DocumentDownloadResult, error)
	adminApproveOrganizerFn func(ctx context.Context, adminID, orgID uuid.UUID, comments *string, ip string) (dto.OrganizerProfileResponse, error)
	adminRejectOrganizerFn  func(ctx context.Context, adminID, orgID uuid.UUID, reason, ip string) (dto.OrganizerProfileResponse, error)
}

func (s *stubOrganizerService) CreateProfile(ctx context.Context, userID uuid.UUID, req dto.CreateOrganizerProfileRequest, ip string) (dto.OrganizerProfileResponse, error) {
	return s.createProfileFn(ctx, userID, req, ip)
}
func (s *stubOrganizerService) GetMyProfile(ctx context.Context, userID uuid.UUID) (dto.OrganizerProfileResponse, error) {
	return s.getMyProfileFn(ctx, userID)
}
func (s *stubOrganizerService) UpdateMyProfile(ctx context.Context, userID uuid.UUID, req dto.UpdateOrganizerProfileRequest, ip string) (dto.OrganizerProfileResponse, error) {
	return s.updateMyProfileFn(ctx, userID, req, ip)
}
func (s *stubOrganizerService) UploadDocument(ctx context.Context, userID uuid.UUID, docType, fileName string, r io.Reader, size int64, ip string) (dto.OrganizerDocumentResponse, error) {
	return s.uploadDocumentFn(ctx, userID, docType, fileName, r, size, ip)
}
func (s *stubOrganizerService) DownloadMyDocument(ctx context.Context, userID, docID uuid.UUID) (dto.DocumentDownloadResult, error) {
	return s.downloadMyDocumentFn(ctx, userID, docID)
}
func (s *stubOrganizerService) DeleteMyDocument(ctx context.Context, userID, docID uuid.UUID, ip string) error {
	return s.deleteMyDocumentFn(ctx, userID, docID, ip)
}
func (s *stubOrganizerService) AdminListOrganizers(ctx context.Context, q dto.AdminOrganizersQuery) ([]dto.OrganizerProfileResponse, dto.Pagination, error) {
	return s.adminListOrganizersFn(ctx, q)
}
func (s *stubOrganizerService) AdminGetOrganizer(ctx context.Context, id uuid.UUID) (dto.OrganizerProfileResponse, error) {
	return s.adminGetOrganizerFn(ctx, id)
}
func (s *stubOrganizerService) AdminDownloadDocument(ctx context.Context, orgID, docID uuid.UUID) (dto.DocumentDownloadResult, error) {
	return s.adminDownloadDocumentFn(ctx, orgID, docID)
}
func (s *stubOrganizerService) AdminApproveOrganizer(ctx context.Context, adminID, orgID uuid.UUID, comments *string, ip string) (dto.OrganizerProfileResponse, error) {
	return s.adminApproveOrganizerFn(ctx, adminID, orgID, comments, ip)
}
func (s *stubOrganizerService) AdminRejectOrganizer(ctx context.Context, adminID, orgID uuid.UUID, reason, ip string) (dto.OrganizerProfileResponse, error) {
	return s.adminRejectOrganizerFn(ctx, adminID, orgID, reason, ip)
}

type stubNotificationService struct {
	listFn     func(ctx context.Context, userID uuid.UUID, q dto.NotificationsQuery) (dto.NotificationListData, dto.Pagination, error)
	markReadFn func(ctx context.Context, userID, notifID uuid.UUID) (dto.NotificationResponse, error)
}

func (s *stubNotificationService) ListMyNotifications(ctx context.Context, userID uuid.UUID, q dto.NotificationsQuery) (dto.NotificationListData, dto.Pagination, error) {
	return s.listFn(ctx, userID, q)
}
func (s *stubNotificationService) MarkAsRead(ctx context.Context, userID, notifID uuid.UUID) (dto.NotificationResponse, error) {
	return s.markReadFn(ctx, userID, notifID)
}

func TestOrganizerHandlerUploadDownloadDeleteAndAdminReview(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	storageSvc, err := storage.NewLocalStorageService(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalStorageService: %v", err)
	}

	pdfBytes := []byte("%PDF-1.7\n1 0 obj << >> endobj\n")
	storedKey := uuid.NewString() + ".pdf"
	if _, err := storageSvc.Save(context.Background(), storedKey, bytes.NewReader(pdfBytes)); err != nil {
		t.Fatalf("seed storage file: %v", err)
	}

	orgUserID := uuid.New()
	adminUserID := uuid.New()
	orgID := uuid.New()
	docID := uuid.New()

	var lastApprovalComments *string
	h := NewOrganizerHandler(&stubOrganizerService{
		uploadDocumentFn: func(_ context.Context, uid uuid.UUID, docType, fileName string, r io.Reader, _ int64, _ string) (dto.OrganizerDocumentResponse, error) {
			if uid != orgUserID || docType != "TIN Certificate" || fileName != "tin.pdf" {
				t.Fatalf("unexpected upload args: uid=%s docType=%q fileName=%q", uid, docType, fileName)
			}
			body, _ := io.ReadAll(r)
			if !bytes.Equal(body, pdfBytes) {
				t.Fatalf("uploaded stream mismatch")
			}
			return dto.OrganizerDocumentResponse{
				ID:           docID,
				OrganizerID:  orgID,
				DocumentType: docType,
				FileName:     fileName,
				MimeType:     "application/pdf",
				FileSize:     int64(len(pdfBytes)),
				UploadedAt:   time.Now().UTC(),
			}, nil
		},
		downloadMyDocumentFn: func(_ context.Context, uid, did uuid.UUID) (dto.DocumentDownloadResult, error) {
			if uid != orgUserID || did != docID {
				return dto.DocumentDownloadResult{}, domain.ErrNotFound
			}
			return dto.DocumentDownloadResult{
				FileName:   "tin;\"evil\"\r\n.pdf",
				MimeType:   "application/pdf",
				FileSize:   int64(len(pdfBytes)),
				StorageKey: storedKey,
			}, nil
		},
		deleteMyDocumentFn: func(_ context.Context, uid, did uuid.UUID, _ string) error {
			if uid != orgUserID || did != docID {
				return domain.ErrNotFound
			}
			return nil
		},
		adminApproveOrganizerFn: func(_ context.Context, aid, oid uuid.UUID, comments *string, _ string) (dto.OrganizerProfileResponse, error) {
			if aid != adminUserID || oid != orgID {
				return dto.OrganizerProfileResponse{}, domain.ErrNotFound
			}
			lastApprovalComments = comments
			return dto.OrganizerProfileResponse{
				ID:               oid,
				ApprovalStatus:   models.ApprovalStatusApproved,
				OrganizationName: "Abebe Events",
			}, nil
		},
		adminRejectOrganizerFn: func(_ context.Context, aid, oid uuid.UUID, reason, _ string) (dto.OrganizerProfileResponse, error) {
			if aid != adminUserID || oid != orgID {
				return dto.OrganizerProfileResponse{}, domain.ErrNotFound
			}
			return dto.OrganizerProfileResponse{
				ID:              oid,
				ApprovalStatus:  models.ApprovalStatusRejected,
				RejectionReason: &reason,
			}, nil
		},
	}, storageSvc)

	r := gin.New()
	r.POST("/api/v1/organizers/me/documents", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, orgUserID)
		h.UploadDocument(c)
	})
	r.GET("/api/v1/organizers/me/documents/:docId", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, orgUserID)
		h.DownloadMyDocument(c)
	})
	r.DELETE("/api/v1/organizers/me/documents/:docId", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, orgUserID)
		h.DeleteMyDocument(c)
	})
	r.PATCH("/api/v1/admin/organizers/:id/approve", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, adminUserID)
		h.AdminApproveOrganizer(c)
	})
	r.PATCH("/api/v1/admin/organizers/:id/reject", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, adminUserID)
		h.AdminRejectOrganizer(c)
	})

	// 1. Multipart upload -> 201 Created
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("document_type", "TIN Certificate")
	fw, err := mw.CreateFormFile("file", "tin.pdf")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write(pdfBytes)
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/organizers/me/documents", &buf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upW := httptest.NewRecorder()
	r.ServeHTTP(upW, upReq)

	if upW.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on multipart upload, got %d (%s)", upW.Code, upW.Body.String())
	}

	// 2. Private binary download -> 200 OK with attachment & nosniff headers and sanitized filename
	dlReq := httptest.NewRequest(http.MethodGet, "/api/v1/organizers/me/documents/"+docID.String(), nil)
	dlW := httptest.NewRecorder()
	r.ServeHTTP(dlW, dlReq)

	if dlW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on download, got %d (%s)", dlW.Code, dlW.Body.String())
	}
	disp := dlW.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disp, `attachment; filename="`) || strings.Contains(disp, "\r") || strings.Contains(disp, "\n") {
		t.Fatalf("unsafe Content-Disposition header: %q", disp)
	}
	if dlW.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", dlW.Header().Get("X-Content-Type-Options"))
	}
	if !bytes.Equal(dlW.Body.Bytes(), pdfBytes) {
		t.Fatalf("downloaded binary payload mismatch")
	}

	// 3. Delete document -> 204 No Content
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/organizers/me/documents/"+docID.String(), nil)
	delW := httptest.NewRecorder()
	r.ServeHTTP(delW, delReq)
	if delW.Code != http.StatusNoContent {
		t.Fatalf("expected 204 No Content on delete, got %d", delW.Code)
	}

	// 4a. Approve organizer with nil body -> 200 OK without comments
	lastApprovalComments = nil
	appReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/organizers/"+orgID.String()+"/approve", nil)
	appW := httptest.NewRecorder()
	r.ServeHTTP(appW, appReq)
	if appW.Code != http.StatusOK || lastApprovalComments != nil {
		t.Fatalf("expected 200 OK with nil comments on empty body, got code=%d comments=%v", appW.Code, lastApprovalComments)
	}

	// 4b. Approve organizer with chunked empty body (ContentLength = -1, io.EOF) -> 200 OK
	chunkedEmptyReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/organizers/"+orgID.String()+"/approve", io.NopCloser(strings.NewReader("")))
	chunkedEmptyReq.ContentLength = -1
	chunkedEmptyW := httptest.NewRecorder()
	r.ServeHTTP(chunkedEmptyW, chunkedEmptyReq)
	if chunkedEmptyW.Code != http.StatusOK || lastApprovalComments != nil {
		t.Fatalf("expected 200 OK on chunked empty body, got code=%d comments=%v", chunkedEmptyW.Code, lastApprovalComments)
	}

	// 4c. Approve organizer with valid JSON comments -> 200 OK with comments
	appCommentsReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/organizers/"+orgID.String()+"/approve", strings.NewReader(`{"comments":"Verified"}`))
	appCommentsReq.Header.Set("Content-Type", "application/json")
	appCommentsW := httptest.NewRecorder()
	r.ServeHTTP(appCommentsW, appCommentsReq)
	if appCommentsW.Code != http.StatusOK || lastApprovalComments == nil || *lastApprovalComments != "Verified" {
		t.Fatalf("expected 200 OK with comments='Verified', got code=%d comments=%v", appCommentsW.Code, lastApprovalComments)
	}

	// 4d. Approve organizer with malformed JSON -> 400 Bad Request
	badAppReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/organizers/"+orgID.String()+"/approve", strings.NewReader(`{"comments":`))
	badAppReq.Header.Set("Content-Type", "application/json")
	badAppW := httptest.NewRecorder()
	r.ServeHTTP(badAppW, badAppReq)
	if badAppW.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request on malformed approve JSON, got %d", badAppW.Code)
	}

	// 5. Reject organizer with missing reason -> 400 Bad Request
	badRejReq := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/organizers/"+orgID.String()+"/reject", strings.NewReader(`{}`))
	badRejReq.Header.Set("Content-Type", "application/json")
	badRejW := httptest.NewRecorder()
	r.ServeHTTP(badRejW, badRejReq)
	if badRejW.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request on missing reject reason, got %d", badRejW.Code)
	}
}

func TestNotificationHandlerListAndMarkRead(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	userID := uuid.New()
	notifID := uuid.New()

	h := NewNotificationHandler(&stubNotificationService{
		listFn: func(_ context.Context, uid uuid.UUID, q dto.NotificationsQuery) (dto.NotificationListData, dto.Pagination, error) {
			if uid != userID || q.IsRead != "false" {
				t.Fatalf("unexpected list args: uid=%s query=%+v", uid, q)
			}
			return dto.NotificationListData{
				Notifications: []dto.NotificationResponse{
					{ID: notifID, Title: "Approved", Message: "Welcome", Type: "ORGANIZER_APPROVED", IsRead: false},
				},
				UnreadCount: 1,
			}, dto.Pagination{Page: 1, Limit: 20, Total: 1, TotalPages: 1}, nil
		},
		markReadFn: func(_ context.Context, uid, nid uuid.UUID) (dto.NotificationResponse, error) {
			if uid != userID || nid != notifID {
				return dto.NotificationResponse{}, domain.ErrForbidden
			}
			return dto.NotificationResponse{ID: nid, Title: "Approved", IsRead: true}, nil
		},
	})

	r := gin.New()
	r.GET("/api/v1/notifications", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, userID)
		h.ListMyNotifications(c)
	})
	r.PATCH("/api/v1/notifications/:id/read", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, userID)
		h.MarkNotificationRead(c)
	})

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/notifications?is_read=false", nil)
	listW := httptest.NewRecorder()
	r.ServeHTTP(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on ListMyNotifications, got %d (%s)", listW.Code, listW.Body.String())
	}

	var listResp struct {
		Data dto.NotificationListData `json:"data"`
	}
	if err := json.Unmarshal(listW.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	if listResp.Data.UnreadCount != 1 || len(listResp.Data.Notifications) != 1 {
		t.Fatalf("unexpected notification list payload: %+v", listResp.Data)
	}

	readReq := httptest.NewRequest(http.MethodPatch, "/api/v1/notifications/"+notifID.String()+"/read", nil)
	readW := httptest.NewRecorder()
	r.ServeHTTP(readW, readReq)
	if readW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on MarkNotificationRead, got %d (%s)", readW.Code, readW.Body.String())
	}
}
