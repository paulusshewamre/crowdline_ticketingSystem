export type CommissionScopeType = 'GLOBAL' | 'ORGANIZER' | 'EVENT';

export interface CommissionRule {
  id: string;
  scope_type: CommissionScopeType;
  organizer_id?: string;
  event_id?: string;
  target_name: string;
  rate: string;
  is_active: boolean;
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface CreateCommissionRuleRequest {
  scope_type: CommissionScopeType;
  organizer_id?: string;
  event_id?: string;
  rate: string;
}

export interface UpdateCommissionRuleRequest {
  rate?: string;
  is_active?: boolean;
}

export interface CommissionRuleListQuery {
  scope_type?: CommissionScopeType | '';
  is_active?: boolean | '';
  page?: number;
  limit?: number;
}
