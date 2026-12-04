-- Rollback: 000003_functions_and_triggers
-- Drops all triggers and trigger functions created in 000003.

-- 3. Audit Log Protection
DROP TRIGGER IF EXISTS trg_audit_logs_prevent_truncate ON audit_logs;
DROP TRIGGER IF EXISTS trg_audit_logs_prevent_update_delete ON audit_logs;
DROP FUNCTION IF EXISTS prevent_audit_log_mutation();

-- 2. Event Capacity Enforcement
DROP TRIGGER IF EXISTS trg_events_enforce_event_capacity ON events;
DROP TRIGGER IF EXISTS trg_ticket_categories_enforce_event_capacity ON ticket_categories;
DROP FUNCTION IF EXISTS enforce_event_capacity();

-- 1. Automatic updated_at Maintenance
DROP TRIGGER IF EXISTS trg_commission_rules_set_updated_at ON commission_rules;
DROP TRIGGER IF EXISTS trg_payments_set_updated_at ON payments;
DROP TRIGGER IF EXISTS trg_orders_set_updated_at ON orders;
DROP TRIGGER IF EXISTS trg_reservations_set_updated_at ON reservations;
DROP TRIGGER IF EXISTS trg_ticket_categories_set_updated_at ON ticket_categories;
DROP TRIGGER IF EXISTS trg_events_set_updated_at ON events;
DROP TRIGGER IF EXISTS trg_organizer_profiles_set_updated_at ON organizer_profiles;
DROP TRIGGER IF EXISTS trg_users_set_updated_at ON users;
DROP FUNCTION IF EXISTS set_updated_at();
