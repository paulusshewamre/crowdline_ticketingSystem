-- Migration: 000003_functions_and_triggers
-- Crowdline Event Ticketing Management System
-- Authoritative design: Phase 1 Version 4.0 (§13.3)

-- ============================================================================
-- 1. AUTOMATIC updated_at MAINTENANCE
-- ============================================================================

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_organizer_profiles_set_updated_at
    BEFORE UPDATE ON organizer_profiles
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_events_set_updated_at
    BEFORE UPDATE ON events
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_ticket_categories_set_updated_at
    BEFORE UPDATE ON ticket_categories
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_reservations_set_updated_at
    BEFORE UPDATE ON reservations
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_orders_set_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_payments_set_updated_at
    BEFORE UPDATE ON payments
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_commission_rules_set_updated_at
    BEFORE UPDATE ON commission_rules
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

-- ============================================================================
-- 2. EVENT CAPACITY ENFORCEMENT
-- ============================================================================
-- Resolves v_event_id by TG_TABLE_NAME so the same function safely handles
-- both events (id) and ticket_categories (event_id), locking the parent events
-- row FOR UPDATE before summing allocated ticket category quantities.

CREATE OR REPLACE FUNCTION enforce_event_capacity() RETURNS TRIGGER AS $$
DECLARE
    v_event_id UUID;
    v_capacity INTEGER;
    v_allocated BIGINT;
BEGIN
    IF TG_TABLE_NAME = 'events' THEN
        v_event_id := COALESCE(NEW.id, OLD.id);
    ELSE
        v_event_id := COALESCE(NEW.event_id, OLD.event_id);
    END IF;

    SELECT capacity INTO v_capacity
    FROM events
    WHERE id = v_event_id
    FOR UPDATE;

    SELECT COALESCE(SUM(total_quantity), 0) INTO v_allocated
    FROM ticket_categories
    WHERE event_id = v_event_id;

    IF v_capacity IS NULL OR v_allocated > v_capacity THEN
        RAISE EXCEPTION 'allocated ticket quantity (%) exceeds event capacity (%)', v_allocated, v_capacity
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ticket_categories_enforce_event_capacity
    AFTER INSERT OR UPDATE OF total_quantity, event_id ON ticket_categories
    FOR EACH ROW
    EXECUTE FUNCTION enforce_event_capacity();

CREATE TRIGGER trg_events_enforce_event_capacity
    AFTER UPDATE OF capacity ON events
    FOR EACH ROW
    EXECUTE FUNCTION enforce_event_capacity();

-- ============================================================================
-- 3. APPEND-ONLY AUDIT LOG PROTECTION
-- ============================================================================

CREATE OR REPLACE FUNCTION prevent_audit_log_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_logs_prevent_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW
    EXECUTE FUNCTION prevent_audit_log_mutation();

CREATE TRIGGER trg_audit_logs_prevent_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT
    EXECUTE FUNCTION prevent_audit_log_mutation();
