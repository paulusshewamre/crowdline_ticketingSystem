package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type stubAuditQueryRepo struct {
	lastFilter repositories.AuditLogListFilter
	records    []repositories.AuditLogRecord
	total      int64
}

func (r *stubAuditQueryRepo) List(_ context.Context, filter repositories.AuditLogListFilter) ([]repositories.AuditLogRecord, int64, error) {
	r.lastFilter = filter
	return r.records, r.total, nil
}

func TestAuditLogServiceListAndSecretScrubbing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	actorID := uuid.New()
	entityID := uuid.New()
	actorName := "Zerabruk Assefa"
	actorEmail := "admin@crowdline-events.et"
	actorRole := "ADMIN"
	ip := "127.0.0.1"

	repo := &stubAuditQueryRepo{
		records: []repositories.AuditLogRecord{
			{
				Entry: models.AuditLog{
					ID:         uuid.New(),
					UserID:     &actorID,
					Action:     "COMMISSION_RULE_CREATED",
					EntityType: "commission_rule",
					EntityID:   &entityID,
					Details: []byte(`{
						"scope_type":"ORGANIZER",
						"new_rate":"7.50",
						"password_hash":"bcrypt-secret",
						"qr_payload":"signed.payload",
						"nested":{"api_key":"sk-live-secret","token_hash":"abc","safe_note":"ok"}
					}`),
					IPAddress: &ip,
					CreatedAt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
				},
				ActorName:  &actorName,
				ActorEmail: &actorEmail,
				ActorRole:  &actorRole,
			},
		},
		total: 1,
	}

	svc, err := NewAuditLogService(repo)
	require.NoError(t, err)

	items, pg, err := svc.ListAuditLogs(ctx, dto.AuditLogListQuery{
		EntityType: "commission_rule",
		Action:     "COMMISSION_RULE_CREATED",
		UserID:     actorID.String(),
		From:       "2026-12-01",
		To:         "2026-12-11",
		Page:       1,
		Limit:      25,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), pg.Total)
	require.Equal(t, 25, pg.Limit)
	require.Len(t, items, 1)
	require.Equal(t, "ORGANIZER", items[0].Details["scope_type"])
	require.Equal(t, "7.50", items[0].Details["new_rate"])
	require.Equal(t, "[REDACTED]", items[0].Details["password_hash"])
	require.Equal(t, "[REDACTED]", items[0].Details["qr_payload"])

	nested, ok := items[0].Details["nested"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "[REDACTED]", nested["api_key"])
	require.Equal(t, "[REDACTED]", nested["token_hash"])
	require.Equal(t, "ok", nested["safe_note"])

	// Invalid user_id -> 400 validation
	_, _, err = svc.ListAuditLogs(ctx, dto.AuditLogListQuery{UserID: "invalid-uuid"})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Invalid date range -> 400 validation
	_, _, err = svc.ListAuditLogs(ctx, dto.AuditLogListQuery{From: "2026-12-15", To: "2026-12-10"})
	require.ErrorIs(t, err, domain.ErrValidation)

	// Invalid limit -> 400 validation
	_, _, err = svc.ListAuditLogs(ctx, dto.AuditLogListQuery{Limit: 500})
	require.ErrorIs(t, err, domain.ErrValidation)
}
