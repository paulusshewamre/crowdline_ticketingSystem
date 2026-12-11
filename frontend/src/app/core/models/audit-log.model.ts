export interface AuditLogEntry {
  id: string;
  user_id?: string;
  actor_name?: string;
  actor_email?: string;
  actor_role?: string;
  action: string;
  entity_type: string;
  entity_id?: string;
  details?: Record<string, unknown>;
  ip_address?: string;
  created_at: string;
}

export interface AuditLogListQuery {
  entity_type?: string;
  action?: string;
  user_id?: string;
  from?: string;
  to?: string;
  page?: number;
  limit?: number;
}
