package services

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type memCommTxMgr struct {
	mu sync.Mutex
}

func (m *memCommTxMgr) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(ctx)
}

type memCommAuditRepo struct {
	mu      sync.Mutex
	entries []models.AuditLog
}

func (r *memCommAuditRepo) Create(_ context.Context, entry *models.AuditLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *entry
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	r.entries = append(r.entries, cp)
	return nil
}

type memCommOrgRepo struct {
	repositories.OrganizerRepository
	orgs map[uuid.UUID]*models.OrganizerProfile
}

func (r *memCommOrgRepo) GetByID(_ context.Context, id uuid.UUID) (*models.OrganizerProfile, error) {
	p, ok := r.orgs[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

type memCommEventRepo struct {
	repositories.EventRepository
	events map[uuid.UUID]*models.Event
}

func (r *memCommEventRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Event, error) {
	ev, ok := r.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return ev, nil
}

type memCommissionRepo struct {
	mu    sync.Mutex
	rules map[uuid.UUID]*models.CommissionRule
	orgs  map[uuid.UUID]string
	evts  map[uuid.UUID]string
	now   func() time.Time
}

func newMemCommissionRepo(orgs map[uuid.UUID]string, evts map[uuid.UUID]string, now func() time.Time) *memCommissionRepo {
	globalID := uuid.New()
	ts := now()
	return &memCommissionRepo{
		rules: map[uuid.UUID]*models.CommissionRule{
			globalID: {
				ID:        globalID,
				ScopeType: models.CommissionScopeGlobal,
				Rate:      "5.00",
				IsActive:  true,
				CreatedAt: ts,
				UpdatedAt: ts,
			},
		},
		orgs: orgs,
		evts: evts,
		now:  now,
	}
}

func (r *memCommissionRepo) LockRuleTarget(_ context.Context, _ models.CommissionScopeType, _, _ *uuid.UUID) error {
	return nil
}

func (r *memCommissionRepo) EnsureDefaultGlobalRule(_ context.Context, defaultRate string) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rule := range r.rules {
		if rule.ScopeType == models.CommissionScopeGlobal && rule.IsActive {
			cp := *rule
			return &cp, nil
		}
	}
	ts := r.now()
	rule := &models.CommissionRule{
		ID:        uuid.New(),
		ScopeType: models.CommissionScopeGlobal,
		Rate:      defaultRate,
		IsActive:  true,
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	r.rules[rule.ID] = rule
	cp := *rule
	return &cp, nil
}

func (r *memCommissionRepo) ResolveActiveRule(_ context.Context, eventID, organizerID uuid.UUID) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rule := range r.rules {
		if rule.IsActive && rule.ScopeType == models.CommissionScopeEvent && rule.EventID != nil && *rule.EventID == eventID {
			cp := *rule
			return &cp, nil
		}
	}
	for _, rule := range r.rules {
		if rule.IsActive && rule.ScopeType == models.CommissionScopeOrganizer && rule.OrganizerID != nil && *rule.OrganizerID == organizerID {
			cp := *rule
			return &cp, nil
		}
	}
	for _, rule := range r.rules {
		if rule.IsActive && rule.ScopeType == models.CommissionScopeGlobal {
			cp := *rule
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *memCommissionRepo) CreateRecord(_ context.Context, _ *models.CommissionRecord) error {
	return nil
}
func (r *memCommissionRepo) GetByOrderID(_ context.Context, _ uuid.UUID) (*models.CommissionRecord, error) {
	return nil, domain.ErrNotFound
}

func (r *memCommissionRepo) targetLabel(rule *models.CommissionRule) string {
	switch rule.ScopeType {
	case models.CommissionScopeGlobal:
		return "Platform Global"
	case models.CommissionScopeOrganizer:
		if rule.OrganizerID != nil {
			return r.orgs[*rule.OrganizerID]
		}
	case models.CommissionScopeEvent:
		if rule.EventID != nil {
			return r.evts[*rule.EventID]
		}
	}
	return ""
}

func (r *memCommissionRepo) ListRules(_ context.Context, filter repositories.CommissionRuleListFilter) ([]repositories.CommissionRuleRecord, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []repositories.CommissionRuleRecord
	for _, rule := range r.rules {
		if filter.ScopeType != nil && rule.ScopeType != *filter.ScopeType {
			continue
		}
		if filter.IsActive != nil && rule.IsActive != *filter.IsActive {
			continue
		}
		all = append(all, repositories.CommissionRuleRecord{
			Rule:       *rule,
			TargetName: r.targetLabel(rule),
		})
	}
	return all, int64(len(all)), nil
}

func (r *memCommissionRepo) GetRuleByID(_ context.Context, id uuid.UUID) (*repositories.CommissionRuleRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &repositories.CommissionRuleRecord{
		Rule:       *rule,
		TargetName: r.targetLabel(rule),
	}, nil
}

func (r *memCommissionRepo) GetRuleByIDForUpdate(_ context.Context, id uuid.UUID) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *rule
	return &cp, nil
}

func (r *memCommissionRepo) LockActiveRuleForTarget(
	_ context.Context,
	scopeType models.CommissionScopeType,
	organizerID, eventID *uuid.UUID,
) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rule := range r.rules {
		if !rule.IsActive || rule.ScopeType != scopeType {
			continue
		}
		switch scopeType {
		case models.CommissionScopeGlobal:
			cp := *rule
			return &cp, nil
		case models.CommissionScopeOrganizer:
			if rule.OrganizerID != nil && organizerID != nil && *rule.OrganizerID == *organizerID {
				cp := *rule
				return &cp, nil
			}
		case models.CommissionScopeEvent:
			if rule.EventID != nil && eventID != nil && *rule.EventID == *eventID {
				cp := *rule
				return &cp, nil
			}
		}
	}
	return nil, nil
}

func (r *memCommissionRepo) DeactivateRule(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	if !ok {
		return domain.ErrNotFound
	}
	rule.IsActive = false
	rule.UpdatedAt = r.now()
	return nil
}

func (r *memCommissionRepo) ActivateRule(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	if !ok {
		return domain.ErrNotFound
	}
	rule.IsActive = true
	rule.UpdatedAt = r.now()
	return nil
}

func (r *memCommissionRepo) CreateRule(_ context.Context, rule *models.CommissionRule) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *rule
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	ts := r.now()
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = ts
	}
	cp.UpdatedAt = ts
	r.rules[cp.ID] = &cp
	out := cp
	return &out, nil
}

func (r *memCommissionRepo) UpdateRuleRate(_ context.Context, id uuid.UUID, rate string) (*models.CommissionRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	rule.Rate = rate
	rule.UpdatedAt = r.now()
	cp := *rule
	return &cp, nil
}

func (r *memCommissionRepo) CountActiveGlobalRules(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var cnt int64
	for _, rule := range r.rules {
		if rule.IsActive && rule.ScopeType == models.CommissionScopeGlobal {
			cnt++
		}
	}
	return cnt, nil
}

func TestCommissionAdminServiceCreateReplaceReactivateAndLastGlobalGuard(t *testing.T) {
	ctx := context.Background()
	adminID := uuid.New()
	orgID := uuid.New()
	evtID := uuid.New()
	fixedNow := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return fixedNow }

	orgRepo := &memCommOrgRepo{
		orgs: map[uuid.UUID]*models.OrganizerProfile{
			orgID: {ID: orgID, OrganizationName: "Addis Events"},
		},
	}
	evtRepo := &memCommEventRepo{
		events: map[uuid.UUID]*models.Event{
			evtID: {ID: evtID, OrganizerID: orgID, Name: "Jazz Night"},
		},
	}
	repo := newMemCommissionRepo(
		map[uuid.UUID]string{orgID: "Addis Events"},
		map[uuid.UUID]string{evtID: "Jazz Night"},
		clock,
	)
	auditRepo := &memCommAuditRepo{}
	txMgr := &memCommTxMgr{}
	svc, err := NewCommissionAdminService(txMgr, repo, orgRepo, evtRepo, auditRepo)
	require.NoError(t, err)
	svc.WithClock(clock)

	_, _, err = svc.ListRules(ctx, "", "", dto.MaxCommissionRulesPage+1, 20)
	var domErr *domain.Error
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "INVALID_PAGINATION", domErr.Code)

	r1, err := svc.CreateOrReplaceRule(ctx, adminID, dto.CreateCommissionRuleRequest{
		ScopeType:   "ORGANIZER",
		OrganizerID: ptrStr(orgID.String()),
		Rate:        "7.5",
	}, nil)
	require.NoError(t, err)
	require.True(t, r1.IsActive)

	r2, err := svc.CreateOrReplaceRule(ctx, adminID, dto.CreateCommissionRuleRequest{
		ScopeType:   "ORGANIZER",
		OrganizerID: ptrStr(orgID.String()),
		Rate:        "8.25",
	}, nil)
	require.NoError(t, err)
	require.False(t, func() bool {
		rec, _ := repo.GetRuleByID(ctx, r1.ID)
		return rec.Rule.IsActive
	}())

	trueVal := true
	reactivated, err := svc.UpdateRule(ctx, adminID, r1.ID, dto.UpdateCommissionRuleRequest{
		IsActive: &trueVal,
	}, nil)
	require.NoError(t, err)
	require.True(t, reactivated.IsActive)

	r2Rec, err := repo.GetRuleByID(ctx, r2.ID)
	require.NoError(t, err)
	require.False(t, r2Rec.Rule.IsActive)

	globalRules, _, err := svc.ListRules(ctx, "GLOBAL", "true", 1, 10)
	require.NoError(t, err)
	require.Len(t, globalRules, 1)

	falseVal := false
	_, err = svc.UpdateRule(ctx, adminID, globalRules[0].ID, dto.UpdateCommissionRuleRequest{
		IsActive: &falseVal,
	}, nil)
	require.ErrorAs(t, err, &domErr)
	require.Equal(t, "LAST_ACTIVE_GLOBAL_COMMISSION_RULE", domErr.Code)
	require.ErrorIs(t, err, domain.ErrConflict)

	extraGlobal, err := repo.CreateRule(ctx, &models.CommissionRule{
		ScopeType: models.CommissionScopeGlobal,
		Rate:      "6.00",
		IsActive:  true,
	})
	require.NoError(t, err)

	deactRes, err := svc.UpdateRule(ctx, adminID, extraGlobal.ID, dto.UpdateCommissionRuleRequest{
		IsActive: &falseVal,
	}, nil)
	require.NoError(t, err)
	require.False(t, deactRes.IsActive)

	cnt, err := repo.CountActiveGlobalRules(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), cnt)
}

func ptrStr(s string) *string { return &s }
