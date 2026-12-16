package dto

import (
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/models"
)

// CreateOrganizerProfileRequest represents the payload for POST /api/v1/organizers (§15.2).
type CreateOrganizerProfileRequest struct {
	OrganizationName   string  `json:"organization_name" binding:"required,min=2,max=200"`
	OrganizationType   *string `json:"organization_type" binding:"omitempty,max=100"`
	RegistrationNumber *string `json:"registration_number" binding:"omitempty,max=100"`
	ContactEmail       string  `json:"contact_email" binding:"required,email,max=255"`
	ContactPhone       string  `json:"contact_phone" binding:"required,min=5,max=30"`
	Address            *string `json:"address" binding:"omitempty,max=2000"`
}

// UpdateOrganizerProfileRequest represents the payload for PUT /api/v1/organizers/me (§15.2).
type UpdateOrganizerProfileRequest struct {
	OrganizationName   string  `json:"organization_name" binding:"required,min=2,max=200"`
	OrganizationType   *string `json:"organization_type" binding:"omitempty,max=100"`
	RegistrationNumber *string `json:"registration_number" binding:"omitempty,max=100"`
	ContactEmail       string  `json:"contact_email" binding:"required,email,max=255"`
	ContactPhone       string  `json:"contact_phone" binding:"required,min=5,max=30"`
	Address            *string `json:"address" binding:"omitempty,max=2000"`
}

// OrganizerOwnerSummary provides basic account context for admin organizer review views.
type OrganizerOwnerSummary struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
	Email    string    `json:"email"`
}

// OrganizerDocumentResponse is the client-safe representation of an uploaded organizer document (§15.2).
// StorageKey is strictly omitted.
type OrganizerDocumentResponse struct {
	ID           uuid.UUID `json:"id"`
	OrganizerID  uuid.UUID `json:"organizer_id"`
	DocumentType string    `json:"document_type"`
	FileName     string    `json:"file_name"`
	MimeType     string    `json:"mime_type"`
	FileSize     int64     `json:"file_size"`
	UploadedAt   time.Time `json:"uploaded_at"`
}

// ToOrganizerDocumentResponse converts a domain OrganizerDocument into a client-safe DTO.
func ToOrganizerDocumentResponse(d *models.OrganizerDocument) OrganizerDocumentResponse {
	if d == nil {
		return OrganizerDocumentResponse{}
	}
	return OrganizerDocumentResponse{
		ID:           d.ID,
		OrganizerID:  d.OrganizerID,
		DocumentType: d.DocumentType,
		FileName:     d.FileName,
		MimeType:     d.MimeType,
		FileSize:     d.FileSize,
		UploadedAt:   d.UploadedAt,
	}
}

// ToOrganizerDocumentResponses converts a slice of domain documents into a non-nil DTO slice.
func ToOrganizerDocumentResponses(docs []models.OrganizerDocument) []OrganizerDocumentResponse {
	out := make([]OrganizerDocumentResponse, 0, len(docs))
	for i := range docs {
		out = append(out, ToOrganizerDocumentResponse(&docs[i]))
	}
	return out
}

// OrganizerProfileResponse is the client-safe representation of an organizer profile (§15.2).
type OrganizerProfileResponse struct {
	ID                 uuid.UUID                   `json:"id"`
	UserID             uuid.UUID                   `json:"user_id"`
	OrganizationName   string                      `json:"organization_name"`
	OrganizationType   *string                     `json:"organization_type"`
	RegistrationNumber *string                     `json:"registration_number"`
	ContactEmail       string                      `json:"contact_email"`
	ContactPhone       string                      `json:"contact_phone"`
	Address            *string                     `json:"address"`
	ApprovalStatus     models.ApprovalStatus       `json:"approval_status"`
	RejectionReason    *string                     `json:"rejection_reason"`
	ReviewedBy         *uuid.UUID                  `json:"reviewed_by"`
	ReviewedAt         *time.Time                  `json:"reviewed_at"`
	CreatedAt          time.Time                   `json:"created_at"`
	UpdatedAt          time.Time                   `json:"updated_at"`
	Documents          []OrganizerDocumentResponse `json:"documents"`
	DocumentCount      int64                       `json:"document_count"`
	Owner              *OrganizerOwnerSummary      `json:"owner,omitempty"`
}

// ToOrganizerProfileResponse converts a domain OrganizerProfile and its documents into a DTO.
func ToOrganizerProfileResponse(
	p *models.OrganizerProfile,
	docs []models.OrganizerDocument,
	docCountOverride *int64,
	owner *OrganizerOwnerSummary,
) OrganizerProfileResponse {
	if p == nil {
		return OrganizerProfileResponse{
			Documents: []OrganizerDocumentResponse{},
		}
	}

	docResponses := ToOrganizerDocumentResponses(docs)
	docCount := int64(len(docResponses))
	if docCountOverride != nil {
		docCount = *docCountOverride
	}

	return OrganizerProfileResponse{
		ID:                 p.ID,
		UserID:             p.UserID,
		OrganizationName:   p.OrganizationName,
		OrganizationType:   p.OrganizationType,
		RegistrationNumber: p.RegistrationNumber,
		ContactEmail:       p.ContactEmail,
		ContactPhone:       p.ContactPhone,
		Address:            p.Address,
		ApprovalStatus:     p.ApprovalStatus,
		RejectionReason:    p.RejectionReason,
		ReviewedBy:         p.ReviewedBy,
		ReviewedAt:         p.ReviewedAt,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
		Documents:          docResponses,
		DocumentCount:      docCount,
		Owner:              owner,
	}
}

// AdminOrganizersQuery represents query parameters for GET /api/v1/admin/organizers (§15.2).
type AdminOrganizersQuery struct {
	Status string `form:"status"`
	Query  string `form:"q"`
	Page   int    `form:"page"`
	Limit  int    `form:"limit"`
}

// ApproveOrganizerRequest represents the optional payload for PATCH /api/v1/admin/organizers/:id/approve (§15.2).
type ApproveOrganizerRequest struct {
	Comments *string `json:"comments" binding:"omitempty,max=1000"`
}

// RejectOrganizerRequest represents the payload for PATCH /api/v1/admin/organizers/:id/reject (§15.2).
type RejectOrganizerRequest struct {
	Reason string `json:"reason" binding:"required,min=3,max=1000"`
}

// DocumentDownloadResult carries private storage metadata from service to binary streaming handler.
// Never serialized as JSON.
type DocumentDownloadResult struct {
	FileName   string `json:"-"`
	MimeType   string `json:"-"`
	FileSize   int64  `json:"-"`
	StorageKey string `json:"-"`
	IsPublic   bool   `json:"-"`
}
