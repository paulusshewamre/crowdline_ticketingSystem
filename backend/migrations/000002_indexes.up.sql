-- Migration: 000002_indexes
-- Crowdline Event Ticketing Management System
-- Authoritative design: Phase 1 Version 4.0 (§13.3)

-- ============================================================================
-- PARTIAL & EXPRESSION UNIQUE INDEXES
-- ============================================================================

-- Case-insensitive user email uniqueness
CREATE UNIQUE INDEX uq_users_email_lower
    ON users (LOWER(email));

-- At most one primary promotional image per event
CREATE UNIQUE INDEX uq_event_images_primary
    ON event_images (event_id)
    WHERE is_primary = TRUE;

-- Unique provider reference per payment provider when present
CREATE UNIQUE INDEX uq_payments_provider_ref
    ON payments (provider, provider_reference)
    WHERE provider_reference IS NOT NULL;

-- At most one in-flight payment attempt per order
CREATE UNIQUE INDEX uq_payments_one_pending_per_order
    ON payments (order_id)
    WHERE status IN ('INITIATING', 'PENDING', 'INITIATION_UNKNOWN');

-- At most one successful payment per order
CREATE UNIQUE INDEX uq_payments_one_success_per_order
    ON payments (order_id)
    WHERE status = 'SUCCESS';

-- At most one active global commission rule
CREATE UNIQUE INDEX uq_active_global_commission
    ON commission_rules (scope_type)
    WHERE scope_type = 'GLOBAL' AND is_active = TRUE;

-- At most one active commission rule per organizer
CREATE UNIQUE INDEX uq_active_organizer_commission
    ON commission_rules (organizer_id)
    WHERE scope_type = 'ORGANIZER' AND is_active = TRUE;

-- At most one active commission rule per event
CREATE UNIQUE INDEX uq_active_event_commission
    ON commission_rules (event_id)
    WHERE scope_type = 'EVENT' AND is_active = TRUE;

-- ============================================================================
-- QUERY & FOREIGN-KEY INDEXES
-- ============================================================================

-- Users
CREATE INDEX idx_users_role_active
    ON users (role, is_active);

-- Organizer Profiles & Documents
CREATE INDEX idx_organizer_profiles_approval_status
    ON organizer_profiles (approval_status);

CREATE INDEX idx_organizer_documents_organizer_id
    ON organizer_documents (organizer_id);

-- Events, Documents & Images
CREATE INDEX idx_events_status_start_date
    ON events (status, start_date);

CREATE INDEX idx_events_category_start_date
    ON events (category, start_date);

CREATE INDEX idx_events_organizer_id_status
    ON events (organizer_id, status);

CREATE INDEX idx_event_documents_event_id
    ON event_documents (event_id);

CREATE INDEX idx_event_images_event_id
    ON event_images (event_id);

-- Ticket Categories
CREATE INDEX idx_ticket_categories_event_id_active
    ON ticket_categories (event_id, is_active);

-- Reservations & Reservation Items
CREATE INDEX idx_reservations_active_expires_at
    ON reservations (expires_at)
    WHERE status = 'ACTIVE';

CREATE INDEX idx_reservations_customer_id_status
    ON reservations (customer_id, status);

CREATE INDEX idx_reservations_event_id_status
    ON reservations (event_id, status);

CREATE INDEX idx_reservation_items_ticket_category_id
    ON reservation_items (ticket_category_id);

-- Orders & Order Items
CREATE INDEX idx_orders_customer_id_created_at
    ON orders (customer_id, created_at DESC);

CREATE INDEX idx_orders_event_id_status
    ON orders (event_id, status);

CREATE INDEX idx_orders_status_created_at
    ON orders (status, created_at DESC);

CREATE INDEX idx_order_items_ticket_category_id
    ON order_items (ticket_category_id);

-- Payments
CREATE INDEX idx_payments_order_id_created_at
    ON payments (order_id, created_at DESC);

CREATE INDEX idx_payments_status_created_at
    ON payments (status, created_at DESC);

-- Tickets
CREATE INDEX idx_tickets_order_item_id_status
    ON tickets (order_item_id, status);

-- Commission Rules & Records
CREATE INDEX idx_commission_rules_organizer_id
    ON commission_rules (organizer_id);

CREATE INDEX idx_commission_rules_event_id
    ON commission_rules (event_id);

CREATE INDEX idx_commission_records_commission_rule_id
    ON commission_records (commission_rule_id);

CREATE INDEX idx_commission_records_created_at
    ON commission_records (created_at);

-- Notifications
CREATE INDEX idx_notifications_user_id_read_created_at
    ON notifications (user_id, is_read, created_at DESC);

-- Audit Logs
CREATE INDEX idx_audit_logs_entity_created_at
    ON audit_logs (entity_type, entity_id, created_at DESC);

CREATE INDEX idx_audit_logs_user_id_created_at
    ON audit_logs (user_id, created_at DESC);

-- Refresh Tokens
CREATE INDEX idx_refresh_tokens_user_id
    ON refresh_tokens (user_id);

CREATE INDEX idx_refresh_tokens_family_id
    ON refresh_tokens (family_id);

CREATE INDEX idx_refresh_tokens_expires_at
    ON refresh_tokens (expires_at);
