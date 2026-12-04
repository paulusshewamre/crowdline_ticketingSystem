-- Rollback: 000001_initial_schema
-- Drops all 18 tables in reverse dependency order.

DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS audit_logs;

DROP TABLE IF EXISTS tickets;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS commission_records;

DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS reservation_items;
DROP TABLE IF EXISTS reservations;

DROP TABLE IF EXISTS commission_rules;

DROP TABLE IF EXISTS event_images;
DROP TABLE IF EXISTS event_documents;
DROP TABLE IF EXISTS ticket_categories;
DROP TABLE IF EXISTS events;

DROP TABLE IF EXISTS organizer_documents;
DROP TABLE IF EXISTS organizer_profiles;
DROP TABLE IF EXISTS users;