
-- Migration: 000001_initial_schema
-- Crowdline Event Ticketing Management System
-- Authoritative design: Phase 1 Version 4.0

-- 1. USERS
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name VARCHAR(150) NOT NULL,
    email VARCHAR(255) NOT NULL,
    password_hash TEXT NOT NULL,
    phone VARCHAR(30),
    role VARCHAR(20) NOT NULL
        CHECK (role IN ('ADMIN', 'ORGANIZER', 'CUSTOMER')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    token_version INTEGER NOT NULL DEFAULT 1
        CHECK (token_version > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_users_email_lower
        CHECK (email = LOWER(email))
);

-- 2. ORGANIZER PROFILES
CREATE TABLE organizer_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE
        REFERENCES users(id) ON DELETE RESTRICT,
    organization_name VARCHAR(200) NOT NULL,
    organization_type VARCHAR(100),
    registration_number VARCHAR(100),
    contact_email VARCHAR(255) NOT NULL,
    contact_phone VARCHAR(30) NOT NULL,
    address TEXT,
    approval_status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (approval_status IN ('PENDING', 'APPROVED', 'REJECTED')),
    rejection_reason TEXT,
    reviewed_by UUID
        REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. ORGANIZER DOCUMENTS
CREATE TABLE organizer_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id UUID NOT NULL
        REFERENCES organizer_profiles(id) ON DELETE RESTRICT,
    document_type VARCHAR(100) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    mime_type VARCHAR(100) NOT NULL,
    file_size BIGINT NOT NULL CHECK (file_size > 0),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- 4. EVENTS
CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id UUID NOT NULL
        REFERENCES organizer_profiles(id) ON DELETE RESTRICT,
    name VARCHAR(200) NOT NULL,
    category VARCHAR(50) NOT NULL
        CHECK (category IN (
            'CONCERT',
            'FESTIVAL',
            'EXHIBITION',
            'SPORTS',
            'CONFERENCE',
            'OTHER'
        )),
    description TEXT NOT NULL,
    start_date TIMESTAMPTZ NOT NULL,
    end_date TIMESTAMPTZ
        CHECK (end_date IS NULL OR end_date >= start_date),
    location TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity > 0),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN (
            'DRAFT',
            'PENDING_REVIEW',
            'CHANGES_REQUESTED',
            'APPROVED',
            'REJECTED',
            'SUSPENDED'
        )),
    review_comments TEXT,
    reviewed_by UUID
        REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    published_at TIMESTAMPTZ,
    suspended_by UUID
        REFERENCES users(id) ON DELETE RESTRICT,
    suspended_at TIMESTAMPTZ,
    suspension_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. EVENT DOCUMENTS
CREATE TABLE event_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL
        REFERENCES events(id) ON DELETE RESTRICT,
    document_type VARCHAR(100) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    mime_type VARCHAR(100) NOT NULL,
    file_size BIGINT NOT NULL CHECK (file_size > 0),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. EVENT IMAGES
CREATE TABLE event_images (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL
        REFERENCES events(id) ON DELETE RESTRICT,
    file_name VARCHAR(255) NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    mime_type VARCHAR(100) NOT NULL,
    file_size BIGINT NOT NULL CHECK (file_size > 0),
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. TICKET CATEGORIES
CREATE TABLE ticket_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL
        REFERENCES events(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    description TEXT NOT NULL,
    price NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    currency TEXT NOT NULL
        CHECK (currency ~ '^[A-Z]{3}$'),
    total_quantity INTEGER NOT NULL
        CHECK (
            total_quantity >= 0
            AND (is_active = FALSE OR total_quantity > 0)
        ),
    sold_quantity INTEGER NOT NULL DEFAULT 0
        CHECK (sold_quantity >= 0),
    reserved_quantity INTEGER NOT NULL DEFAULT 0
        CHECK (reserved_quantity >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_ticket_categories_event_name
        UNIQUE (event_id, name),

    CONSTRAINT chk_ticket_categories_capacity
        CHECK (sold_quantity + reserved_quantity <= total_quantity)
);

-- 8. RESERVATIONS
CREATE TABLE reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL
        REFERENCES users(id) ON DELETE RESTRICT,
    event_id UUID NOT NULL
        REFERENCES events(id) ON DELETE RESTRICT,
    status VARCHAR(30) NOT NULL DEFAULT 'ACTIVE'
        CHECK (status IN (
            'ACTIVE',
            'CONFIRMED',
            'EXPIRED',
            'CANCELLED'
        )),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9. RESERVATION ITEMS
CREATE TABLE reservation_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reservation_id UUID NOT NULL
        REFERENCES reservations(id) ON DELETE CASCADE,
    ticket_category_id UUID NOT NULL
        REFERENCES ticket_categories(id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(12,2) NOT NULL CHECK (unit_price >= 0),

    CONSTRAINT uq_reservation_items_reservation_category
        UNIQUE (reservation_id, ticket_category_id)
);


-- 10. ORDERS
CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number VARCHAR(50) NOT NULL UNIQUE,
    customer_id UUID NOT NULL
        REFERENCES users(id) ON DELETE RESTRICT,
    event_id UUID NOT NULL
        REFERENCES events(id) ON DELETE RESTRICT,
    reservation_id UUID NOT NULL UNIQUE
        REFERENCES reservations(id) ON DELETE RESTRICT,
    total_amount NUMERIC(12,2) NOT NULL
        CHECK (total_amount >= 0),
    currency TEXT NOT NULL
        CHECK (currency ~ '^[A-Z]{3}$'),
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN (
            'PENDING',
            'CONFIRMED',
            'FAILED',
            'CANCELLED',
            'EXPIRED',
            'REFUND_REQUIRED',
            'REFUNDED'
        )),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11. ORDER ITEMS
CREATE TABLE order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL
        REFERENCES orders(id) ON DELETE RESTRICT,
    ticket_category_id UUID NOT NULL
        REFERENCES ticket_categories(id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(12,2) NOT NULL
        CHECK (unit_price >= 0),
    line_total NUMERIC(12,2) NOT NULL
        CHECK (line_total = quantity * unit_price),

    CONSTRAINT uq_order_items_order_category
        UNIQUE (order_id, ticket_category_id)
);

-- 12. PAYMENTS
CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL
        REFERENCES orders(id) ON DELETE RESTRICT,
    provider VARCHAR(50) NOT NULL DEFAULT 'SKYPAY',
    payment_reference VARCHAR(100) NOT NULL UNIQUE,
    provider_reference VARCHAR(150),
    idempotency_key VARCHAR(150) NOT NULL,
    amount NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    currency TEXT NOT NULL
        CHECK (currency ~ '^[A-Z]{3}$'),
    status VARCHAR(30) NOT NULL DEFAULT 'INITIATING'
        CHECK (status IN (
            'INITIATING',
            'PENDING',
            'INITIATION_UNKNOWN',
            'SUCCESS',
            'FAILED',
            'CANCELLED'
        )),
    failure_reason TEXT,
    raw_provider_payload JSONB,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_payments_order_idempotency
        UNIQUE (order_id, idempotency_key)
);

-- 13. TICKETS
CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_number VARCHAR(100) NOT NULL UNIQUE,
    order_item_id UUID NOT NULL
        REFERENCES order_items(id) ON DELETE RESTRICT,
    ticket_sequence INTEGER NOT NULL
        CHECK (ticket_sequence > 0),
    qr_payload TEXT NOT NULL UNIQUE,
    qr_token_hash TEXT NOT NULL UNIQUE,
    status VARCHAR(30) NOT NULL DEFAULT 'VALID'
        CHECK (status IN (
            'VALID',
            'USED',
            'CANCELLED',
            'SUSPENDED'
        )),
    issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    checked_in_at TIMESTAMPTZ,

    CONSTRAINT uq_tickets_order_item_sequence
        UNIQUE (order_item_id, ticket_sequence)
);

-- 14. COMMISSION RULES
CREATE TABLE commission_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    scope_type VARCHAR(20) NOT NULL
        CHECK (scope_type IN ('GLOBAL', 'ORGANIZER', 'EVENT')),
    organizer_id UUID
        REFERENCES organizer_profiles(id) ON DELETE RESTRICT,
    event_id UUID
        REFERENCES events(id) ON DELETE RESTRICT,
    rate NUMERIC(5,2) NOT NULL
        CHECK (rate >= 0 AND rate <= 100),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID
        REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_commission_rules_scope
        CHECK (
            (scope_type = 'GLOBAL'
                AND organizer_id IS NULL
                AND event_id IS NULL)
            OR
            (scope_type = 'ORGANIZER'
                AND organizer_id IS NOT NULL
                AND event_id IS NULL)
            OR
            (scope_type = 'EVENT'
                AND event_id IS NOT NULL
                AND organizer_id IS NULL)
        )
);

-- 15. COMMISSION RECORDS
CREATE TABLE commission_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL UNIQUE
        REFERENCES orders(id) ON DELETE RESTRICT,
    commission_rule_id UUID NOT NULL
        REFERENCES commission_rules(id) ON DELETE RESTRICT,
    gross_amount NUMERIC(12,2) NOT NULL
        CHECK (gross_amount >= 0),
    currency TEXT NOT NULL
        CHECK (currency ~ '^[A-Z]{3}$'),
    commission_rate NUMERIC(5,2) NOT NULL
        CHECK (commission_rate >= 0 AND commission_rate <= 100),
    commission_amount NUMERIC(12,2) NOT NULL
        CHECK (commission_amount >= 0),
    organizer_net_amount NUMERIC(12,2) NOT NULL
        CHECK (organizer_net_amount >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_commission_amounts
        CHECK (
            commission_amount + organizer_net_amount = gross_amount
        )
);


-- 16. NOTIFICATIONS
CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    message TEXT NOT NULL,
    type VARCHAR(50) NOT NULL,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 17. AUDIT LOGS
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID
        REFERENCES users(id) ON DELETE SET NULL,
    action VARCHAR(100) NOT NULL,
    entity_type VARCHAR(100) NOT NULL,
    entity_id UUID,
    details JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 18. REFRESH TOKENS
CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    parent_token_id UUID
        REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    revoke_reason VARCHAR(50),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);