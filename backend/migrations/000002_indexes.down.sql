-- Rollback: 000002_indexes
-- Drops all partial/expression unique indexes and query/foreign-key indexes.

-- Query & Foreign-Key Indexes
DROP INDEX IF EXISTS idx_refresh_tokens_expires_at;
DROP INDEX IF EXISTS idx_refresh_tokens_family_id;
DROP INDEX IF EXISTS idx_refresh_tokens_user_id;

DROP INDEX IF EXISTS idx_audit_logs_user_id_created_at;
DROP INDEX IF EXISTS idx_audit_logs_entity_created_at;

DROP INDEX IF EXISTS idx_notifications_user_id_read_created_at;

DROP INDEX IF EXISTS idx_commission_records_created_at;
DROP INDEX IF EXISTS idx_commission_records_commission_rule_id;
DROP INDEX IF EXISTS idx_commission_rules_event_id;
DROP INDEX IF EXISTS idx_commission_rules_organizer_id;

DROP INDEX IF EXISTS idx_tickets_order_item_id_status;

DROP INDEX IF EXISTS idx_payments_status_created_at;
DROP INDEX IF EXISTS idx_payments_order_id_created_at;

DROP INDEX IF EXISTS idx_order_items_ticket_category_id;
DROP INDEX IF EXISTS idx_orders_status_created_at;
DROP INDEX IF EXISTS idx_orders_event_id_status;
DROP INDEX IF EXISTS idx_orders_customer_id_created_at;

DROP INDEX IF EXISTS idx_reservation_items_ticket_category_id;
DROP INDEX IF EXISTS idx_reservations_event_id_status;
DROP INDEX IF EXISTS idx_reservations_customer_id_status;
DROP INDEX IF EXISTS idx_reservations_active_expires_at;

DROP INDEX IF EXISTS idx_ticket_categories_event_id_active;

DROP INDEX IF EXISTS idx_event_images_event_id;
DROP INDEX IF EXISTS idx_event_documents_event_id;
DROP INDEX IF EXISTS idx_events_organizer_id_status;
DROP INDEX IF EXISTS idx_events_category_start_date;
DROP INDEX IF EXISTS idx_events_status_start_date;

DROP INDEX IF EXISTS idx_organizer_documents_organizer_id;
DROP INDEX IF EXISTS idx_organizer_profiles_approval_status;

DROP INDEX IF EXISTS idx_users_role_active;

-- Partial & Expression Unique Indexes
DROP INDEX IF EXISTS uq_active_event_commission;
DROP INDEX IF EXISTS uq_active_organizer_commission;
DROP INDEX IF EXISTS uq_active_global_commission;
DROP INDEX IF EXISTS uq_payments_one_success_per_order;
DROP INDEX IF EXISTS uq_payments_one_pending_per_order;
DROP INDEX IF EXISTS uq_payments_provider_ref;
DROP INDEX IF EXISTS uq_event_images_primary;
DROP INDEX IF EXISTS uq_users_email_lower;
