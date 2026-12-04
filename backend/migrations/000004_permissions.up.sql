-- Migration: 000004_permissions
-- DAFTECH Event Ticketing Management System
-- Authoritative design: Phase 1 Version 4.0 (§13.3, §16, DEC-32)
--
-- Restricts the application database role (daftech_app) to SELECT and INSERT
-- only on audit_logs while granting standard DML access to the remaining
-- operational tables. Password / LOGIN configuration for daftech_app must be
-- provisioned outside migrations by the environment/DBA.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'daftech_app') THEN
        CREATE ROLE daftech_app NOLOGIN;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO daftech_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON
    users,
    organizer_profiles,
    organizer_documents,
    events,
    event_documents,
    event_images,
    ticket_categories,
    reservations,
    reservation_items,
    orders,
    order_items,
    payments,
    tickets,
    commission_rules,
    commission_records,
    notifications,
    refresh_tokens
TO daftech_app;

-- Append-only permissions on audit_logs
REVOKE ALL ON audit_logs FROM PUBLIC;
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM daftech_app;
GRANT SELECT, INSERT ON audit_logs TO daftech_app;
