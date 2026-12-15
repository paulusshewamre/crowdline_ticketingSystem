package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/dto"
	"crowdline/backend/internal/models"
	"crowdline/backend/internal/repositories"
)

type CommissionAdminService struct {
	txMgr     repositories.TransactionManager
	commRepo  repositories.CommissionRepository
	orgRepo   repositories.OrganizerRepository
	eventRepo repositories.EventRepository
	auditRepo repositories.AuditLogRepository
	now       func() time.Time
}

func NewCommissionAdminService(
	txMgr repositories.TransactionManager,
	commRepo repositories.CommissionRepository,
	orgRepo repositories.OrganizerRepository,
	eventRepo repositories.EventRepository,
	auditRepo repositories.AuditLogRepository,
) (*CommissionAdminService, error) {
	if txMgr == nil || commRepo == nil || orgRepo == nil || eventRepo == nil {
		return nil, fmt.Errorf("commission admin service requires txMgr, commRepo, orgRepo, and eventRepo")
	}
	return &CommissionAdminService{
		txMgr:     txMgr,
		commRepo:  commRepo,
		orgRepo:   orgRepo,
		eventRepo: eventRepo,
		auditRepo: auditRepo,
		now:       func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *CommissionAdminService) WithClock(now func() time.Time) *CommissionAdminService {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *CommissionAdminService) ListRules(
	ctx context.Context,
	scopeRaw string,
	isActiveRaw string,
	page, limit int,
) ([]dto.CommissionRuleResponse, dto.Pagination, error) {
	var scopePtr *models.CommissionScopeType
	if sTrim := strings.TrimSpace(strings.ToUpper(scopeRaw)); sTrim != "" {
		st := models.CommissionScopeType(sTrim)
		switch st {
		case models.CommissionScopeGlobal, models.CommissionScopeOrganizer, models.CommissionScopeEvent:
			scopePtr = &st
		default:
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_SCOPE_TYPE",
				"scope_type must be one of GLOBAL, ORGANIZER, or EVENT",
				nil,
			)
		}
	}

	var activePtr *bool
	if aTrim := strings.TrimSpace(strings.ToLower(isActiveRaw)); aTrim != "" {
		switch aTrim {
		case "true", "1":
			b := true
			activePtr = &b
		case "false", "0":
			b := false
			activePtr = &b
		default:
			return nil, dto.Pagination{}, domain.NewError(
				domain.ErrValidation,
				"INVALID_IS_ACTIVE",
				"is_active must be true or false",
				nil,
			)
		}
	}

	if page < 1 || page > dto.MaxCommissionRulesPage {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGINATION",
			fmt.Sprintf("page must be between 1 and %d", dto.MaxCommissionRulesPage),
			nil,
		)
	}
	if limit < 1 || limit > 100 {
		return nil, dto.Pagination{}, domain.NewError(
			domain.ErrValidation,
			"INVALID_PAGINATION",
			"limit must be between 1 and 100",
			nil,
		)
	}

	records, total, err := s.commRepo.ListRules(ctx, repositories.CommissionRuleListFilter{
		ScopeType: scopePtr,
		IsActive:  activePtr,
		Page:      page,
		Limit:     limit,
	})
	if err != nil {
		return nil, dto.Pagination{}, err
	}

	items := make([]dto.CommissionRuleResponse, 0, len(records))
	for _, rec := range records {
		items = append(items, toCommissionRuleResponse(rec))
	}

	totalPages := total / int64(limit)
	if total%int64(limit) != 0 {
		totalPages++
	}

	return items, dto.Pagination{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func (s *CommissionAdminService) CreateOrReplaceRule(
	ctx context.Context,
	adminID uuid.UUID,
	req dto.CreateCommissionRuleRequest,
	ipAddress *string,
) (*dto.CommissionRuleResponse, error) {
	if adminID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	_, formattedRate, err := dto.ParseRateString(req.Rate)
	if err != nil {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_COMMISSION_RATE", err.Error(), nil)
	}

	scopeType := models.CommissionScopeType(strings.TrimSpace(strings.ToUpper(req.ScopeType)))
	var orgID *uuid.UUID
	var evtID *uuid.UUID
	targetName := "Platform Global"

	switch scopeType {
	case models.CommissionScopeGlobal:
		if (req.OrganizerID != nil && strings.TrimSpace(*req.OrganizerID) != "") ||
			(req.EventID != nil && strings.TrimSpace(*req.EventID) != "") {
			return nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_SCOPE_TARGET",
				"GLOBAL commission rules cannot specify organizer_id or event_id",
				nil,
			)
		}
	case models.CommissionScopeOrganizer:
		if req.EventID != nil && strings.TrimSpace(*req.EventID) != "" {
			return nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_SCOPE_TARGET",
				"ORGANIZER commission rules cannot specify event_id",
				nil,
			)
		}
		if req.OrganizerID == nil || strings.TrimSpace(*req.OrganizerID) == "" {
			return nil, domain.NewError(
				domain.ErrValidation,
				"MISSING_ORGANIZER_ID",
				"organizer_id is required for ORGANIZER commission rules",
				nil,
			)
		}
		parsedOrg, parseErr := uuid.Parse(strings.TrimSpace(*req.OrganizerID))
		if parseErr != nil {
			return nil, domain.NewError(domain.ErrValidation, "INVALID_ORGANIZER_ID", "organizer_id must be a valid UUID", nil)
		}
		orgProfile, getErr := s.orgRepo.GetByID(ctx, parsedOrg)
		if getErr != nil {
			return nil, getErr
		}
		orgID = &parsedOrg
		targetName = orgProfile.OrganizationName
	case models.CommissionScopeEvent:
		if req.OrganizerID != nil && strings.TrimSpace(*req.OrganizerID) != "" {
			return nil, domain.NewError(
				domain.ErrValidation,
				"INVALID_SCOPE_TARGET",
				"EVENT commission rules cannot specify organizer_id",
				nil,
			)
		}
		if req.EventID == nil || strings.TrimSpace(*req.EventID) == "" {
			return nil, domain.NewError(
				domain.ErrValidation,
				"MISSING_EVENT_ID",
				"event_id is required for EVENT commission rules",
				nil,
			)
		}
		parsedEvt, parseErr := uuid.Parse(strings.TrimSpace(*req.EventID))
		if parseErr != nil {
			return nil, domain.NewError(domain.ErrValidation, "INVALID_EVENT_ID", "event_id must be a valid UUID", nil)
		}
		evt, getErr := s.eventRepo.GetByID(ctx, parsedEvt)
		if getErr != nil {
			return nil, getErr
		}
		evtID = &parsedEvt
		targetName = evt.Name
	default:
		return nil, domain.NewError(
			domain.ErrValidation,
			"INVALID_SCOPE_TYPE",
			"scope_type must be one of GLOBAL, ORGANIZER, or EVENT",
			nil,
		)
	}

	var createdRule *models.CommissionRule
	var replacedID *uuid.UUID
	var previousRate string

	err = s.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		if lockErr := s.commRepo.LockRuleTarget(txCtx, scopeType, orgID, evtID); lockErr != nil {
			return lockErr
		}

		prevActive, lockErr := s.commRepo.LockActiveRuleForTarget(txCtx, scopeType, orgID, evtID)
		if lockErr != nil {
			return lockErr
		}
		if prevActive != nil {
			prevID := prevActive.ID
			replacedID = &prevID
			previousRate = prevActive.Rate
			if deactErr := s.commRepo.DeactivateRule(txCtx, prevActive.ID); deactErr != nil {
				return deactErr
			}
		}

		nowTS := s.now()
		newRule := &models.CommissionRule{
			ScopeType:   scopeType,
			OrganizerID: orgID,
			EventID:     evtID,
			Rate:        formattedRate,
			IsActive:    true,
			CreatedBy:   &adminID,
			CreatedAt:   nowTS,
			UpdatedAt:   nowTS,
		}
		ins, createErr := s.commRepo.CreateRule(txCtx, newRule)
		if createErr != nil {
			return createErr
		}
		createdRule = ins

		if s.auditRepo != nil {
			details, marshalErr := json.Marshal(map[string]any{
				"scope_type":       scopeType,
				"organizer_id":     orgID,
				"event_id":         evtID,
				"new_rate":         formattedRate,
				"previous_rate":    previousRate,
				"replaced_rule_id": replacedID,
			})
			if marshalErr != nil {
				return fmt.Errorf("marshal commission rule audit details: %w", marshalErr)
			}
			auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
				UserID:     &adminID,
				Action:     "COMMISSION_RULE_CREATED",
				EntityType: "commission_rule",
				EntityID:   &createdRule.ID,
				Details:    details,
				IPAddress:  ipAddress,
				CreatedAt:  nowTS,
			})
			if auditErr != nil {
				return auditErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	resp := toCommissionRuleResponse(repositories.CommissionRuleRecord{
		Rule:       *createdRule,
		TargetName: targetName,
	})
	return &resp, nil
}

func (s *CommissionAdminService) UpdateRule(
	ctx context.Context,
	adminID uuid.UUID,
	ruleID uuid.UUID,
	req dto.UpdateCommissionRuleRequest,
	ipAddress *string,
) (*dto.CommissionRuleResponse, error) {
	if adminID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	if req.Rate == nil && req.IsActive == nil {
		return nil, domain.NewError(
			domain.ErrValidation,
			"EMPTY_UPDATE",
			"At least one of rate or is_active must be provided",
			nil,
		)
	}

	var formattedRate string
	if req.Rate != nil {
		_, parsed, err := dto.ParseRateString(*req.Rate)
		if err != nil {
			return nil, domain.NewError(domain.ErrValidation, "INVALID_COMMISSION_RATE", err.Error(), nil)
		}
		formattedRate = parsed
	}

	err := s.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		existing, err := s.commRepo.GetRuleByIDForUpdate(txCtx, ruleID)
		if err != nil {
			return err
		}

		if lockErr := s.commRepo.LockRuleTarget(txCtx, existing.ScopeType, existing.OrganizerID, existing.EventID); lockErr != nil {
			return lockErr
		}

		oldRate := existing.Rate
		oldActive := existing.IsActive
		action := "COMMISSION_RULE_UPDATED"

		if req.IsActive != nil && !*req.IsActive && existing.IsActive {
			if existing.ScopeType == models.CommissionScopeGlobal {
				activeGlobalCount, cntErr := s.commRepo.CountActiveGlobalRules(txCtx)
				if cntErr != nil {
					return cntErr
				}
				if activeGlobalCount <= 1 {
					return domain.NewError(
						domain.ErrConflict,
						"LAST_ACTIVE_GLOBAL_COMMISSION_RULE",
						"Cannot deactivate the last active GLOBAL commission rule",
						nil,
					)
				}
			}
			if deactErr := s.commRepo.DeactivateRule(txCtx, existing.ID); deactErr != nil {
				return deactErr
			}
			action = "COMMISSION_RULE_DEACTIVATED"
		}

		if req.IsActive != nil && *req.IsActive && !existing.IsActive {
			otherActive, lockErr := s.commRepo.LockActiveRuleForTarget(txCtx, existing.ScopeType, existing.OrganizerID, existing.EventID)
			if lockErr != nil {
				return lockErr
			}
			if otherActive != nil && otherActive.ID != existing.ID {
				if deactErr := s.commRepo.DeactivateRule(txCtx, otherActive.ID); deactErr != nil {
					return deactErr
				}
			}
			if actErr := s.commRepo.ActivateRule(txCtx, existing.ID); actErr != nil {
				return actErr
			}
			action = "COMMISSION_RULE_ACTIVATED"
		}

		if req.Rate != nil {
			if _, updErr := s.commRepo.UpdateRuleRate(txCtx, existing.ID, formattedRate); updErr != nil {
				return updErr
			}
		}

		if s.auditRepo != nil {
			nowTS := s.now()
			effectiveRate := oldRate
			if req.Rate != nil {
				effectiveRate = formattedRate
			}
			details, marshalErr := json.Marshal(map[string]any{
				"rule_id":          existing.ID,
				"scope_type":       existing.ScopeType,
				"previous_rate":    oldRate,
				"new_rate":         effectiveRate,
				"previous_active":  oldActive,
				"requested_active": req.IsActive,
			})
			if marshalErr != nil {
				return fmt.Errorf("marshal commission rule update audit details: %w", marshalErr)
			}
			if auditErr := s.auditRepo.Create(txCtx, &models.AuditLog{
				UserID:     &adminID,
				Action:     action,
				EntityType: "commission_rule",
				EntityID:   &existing.ID,
				Details:    details,
				IPAddress:  ipAddress,
				CreatedAt:  nowTS,
			}); auditErr != nil {
				return auditErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	rec, err := s.commRepo.GetRuleByID(ctx, ruleID)
	if err != nil {
		return nil, err
	}
	resp := toCommissionRuleResponse(*rec)
	return &resp, nil
}

func toCommissionRuleResponse(rec repositories.CommissionRuleRecord) dto.CommissionRuleResponse {
	targetName := strings.TrimSpace(rec.TargetName)
	if targetName == "" {
		switch rec.Rule.ScopeType {
		case models.CommissionScopeGlobal:
			targetName = "Platform Global"
		case models.CommissionScopeOrganizer:
			targetName = "Organizer"
		case models.CommissionScopeEvent:
			targetName = "Event"
		}
	}
	return dto.CommissionRuleResponse{
		ID:          rec.Rule.ID,
		ScopeType:   rec.Rule.ScopeType,
		OrganizerID: rec.Rule.OrganizerID,
		EventID:     rec.Rule.EventID,
		TargetName:  targetName,
		Rate:        rec.Rule.Rate,
		IsActive:    rec.Rule.IsActive,
		CreatedBy:   rec.Rule.CreatedBy,
		CreatedAt:   rec.Rule.CreatedAt,
		UpdatedAt:   rec.Rule.UpdatedAt,
	}
}
