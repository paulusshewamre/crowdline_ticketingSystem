-- Rollback: 000004_permissions
-- Reverses privileges granted to daftech_app without dropping the cluster-wide role.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'daftech_app') THEN
        REVOKE ALL ON audit_logs FROM daftech_app;

        REVOKE SELECT, INSERT, UPDATE, DELETE ON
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
        FROM daftech_app;

        REVOKE USAGE ON SCHEMA public FROM daftech_app;
    END IF;
END
$$;
