package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/repositories"
)

// AuditLogService exposes read-only chronological audit trail querying for Administrators (FR-18, DEC-32).
type AuditLogService struct {
	auditQueryRepo repositories.AuditLogQueryRepository
}

// NewAuditLogService constructs an AuditLogService.
func NewAuditLogService(auditQueryRepo repositories.AuditLogQueryRepository) (*AuditLogService, error) {
	if auditQueryRepo == nil {
		return nil, fmt.Errorf("audit log service requires auditQueryRepo")
	}
	return &AuditLogService{auditQueryRepo: auditQueryRepo}, nil
}

func (s *AuditLogService) ListAuditLogs(
	ctx context.Context,
	q dto.AuditLogListQuery,
) ([]dto.AuditLogResponse, dto.Pagination, error) {
	var userIDPtr *uuid.UUID
	if raw := strings.TrimSpace(q.UserID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_USER_ID",
				"user_id must be a valid UUID",
				map[string]string{"field": "user_id"},
			)
		}
		userIDPtr = &parsed
	}

	fromPtr, toPtr, err := dto.ParseDateRange(q.From, q.To)
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	page := q.Page
	if page < 0 {
		return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "page must be a positive integer", nil)
	}
	if page == 0 {
		page = 1
	}

	limit := q.Limit
	if limit < 0 || limit > 100 {
		return nil, dto.Pagination{}, domain.NewError(domain.ErrValidation, "INVALID_PAGINATION", "limit must be between 1 and 100", nil)
	}
	if limit == 0 {
		limit = 20
	}

	records, total, err := s.auditQueryRepo.List(ctx, repositories.AuditLogListFilter{
		EntityType: strings.TrimSpace(q.EntityType),
		Action:     strings.TrimSpace(q.Action),
		UserID:     userIDPtr,
		From:       fromPtr,
		To:         toPtr,
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	out := make([]dto.AuditLogResponse, 0, len(records))
	for _, rec := range records {
		out = append(out, dto.AuditLogResponse{
			ID:         rec.Entry.ID,
			UserID:     rec.Entry.UserID,
			ActorName:  rec.ActorName,
			ActorEmail: rec.ActorEmail,
			ActorRole:  rec.ActorRole,
			Action:     rec.Entry.Action,
			EntityType: rec.Entry.EntityType,
			EntityID:   rec.Entry.EntityID,
			Details:    dto.SanitizeAuditDetails(rec.Entry.Details),
			IPAddress:  rec.Entry.IPAddress,
			CreatedAt:  rec.Entry.CreatedAt,
		})
	}

	var totalPages int64
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}
	return out, dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}
