# DAFTECH EVENT TICKETING MANAGEMENT SYSTEM
## Phase 1: Final Requirements Specification, System Architecture & Database Design

**Document Status:** FROZEN — Authoritative Implementation-Ready Phase 1 Baseline  
**Version:** 4.0 (Final Phase 1 Freeze)  
**Authoritative Business Reference:** [DAFTech_Event_Ticketing_System_Internship_SRS.pdf](file:///home/blart/Documents/Daftech/docs/phase1/DAFTech_Event_Ticketing_System_Internship_SRS.pdf)  
**Technology Stack (Locked):** **Golang** (Backend REST API) · **Angular** (Frontend SPA) · **PostgreSQL** (Relational Database) · **SkyPay** (Payment Gateway)

**Companion Phase 1 Records:**
- Issue Resolution & Freeze Report: [PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md](file:///home/blart/Documents/Daftech/docs/phase1/PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md)
- Decisions & Open Questions Register: [phase-1-final-decisions.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-final-decisions.md)
- Final Consistency Validation: [phase-1-final-validation.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-final-validation.md)
- Historical Evaluation & Traceability: [requirements-coverage-matrix.md](file:///home/blart/Documents/Daftech/docs/phase1/requirements-coverage-matrix.md), [phase-1-review-report.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-review-report.md) *(historical initial-draft review; superseded by v4.0 baseline)*

> **Authority & Traceability Legend:**
> - **`[SRS]`** — Requirement directly mandated by the original DAFTech SRS.
> - **`[Tech-Decision]`** — Approved technical implementation decision for Golang, Angular, and PostgreSQL.
> - **`[Assumption]`** — Conservative, configurable proposed behavior where the SRS is silent (not yet confirmed as a business mandate).
> - **`[External-Dep]`** — Behavior or contract dependent on an external service (SkyPay).
> - **`[Open-Question]`** — Business policy or external detail requiring confirmation from DAFTech / project stakeholder before or during the target implementation phase.

---

## TABLE OF CONTENTS

1. [Project Overview](#1-project-overview)
2. [Objectives and Scope](#2-objectives-and-scope)
3. [System Actors and Permissions](#3-system-actors-and-permissions)
4. [Functional Requirements (With Acceptance Criteria)](#4-functional-requirements)
5. [Non-Functional Requirements](#5-non-functional-requirements)
6. [Business Rules](#6-business-rules)
7. [Complete Business Workflows](#7-complete-business-workflows)
8. [System Architecture](#8-system-architecture)
9. [Backend Architecture (Golang)](#9-backend-architecture-golang)
10. [Frontend Architecture (Angular)](#10-frontend-architecture-angular)
11. [Technology Stack](#11-technology-stack)
12. [Project Structure](#12-project-structure)
13. [Complete PostgreSQL Database Design](#13-complete-postgresql-database-design)
14. [Entity Relationship Diagram & Relationships](#14-entity-relationship-diagram--relationships)
15. [REST API Specification](#15-rest-api-specification)
16. [Security Design](#16-security-design)
17. [Testing Strategy](#17-testing-strategy)
18. [External Integration Design (SkyPay & File Storage)](#18-external-integration-design)
19. [Important Technical Decisions, Assumptions & Open Questions](#19-important-technical-decisions-assumptions--open-questions)
20. [Implementation Roadmap](#20-implementation-roadmap)

---

## 1. PROJECT OVERVIEW

**[SRS]** DAFTech Social requires a secure, reliable, and scalable **Event Ticketing Management System**. The platform connects **Event Organizers** and **Customers** under the supervision of **System Administrators**:

- **Event Organizers** register, submit organization and contact details, await administrative approval, register and manage events, upload legal permits and promotional images, configure ticket categories and package benefits, sell tickets online, monitor sales and transactions on an isolated dashboard, verify attendee tickets at event entrances, and export financial/operational reports.
- **Customers** browse approved events, search and filter by category, date, and location, select ticket categories and quantities, temporarily reserve inventory during checkout, pay online through the **SkyPay Payment Gateway** (a DAFTech payment product), receive unique electronic tickets with QR codes upon verified payment confirmation, and view and download their purchased tickets as PDFs.
- **System Administrators** manage platform users, review and approve/reject organizer registrations, review/approve/reject/request corrections for/suspend events, configure global/organizer/event commission percentages, monitor transactions and system KPIs, audit critical actions, and generate/export all 8 platform reports.

**Approved Implementation Stack:**
- **Backend:** Go (Golang) REST API *(intentionally substituted for ASP.NET Core 9 / C# / Entity Framework Core)*
- **Frontend:** Angular (TypeScript SPA)
- **Database:** PostgreSQL

---

## 2. OBJECTIVES AND SCOPE

### 2.1 Project Objectives `[SRS]`
1. Deliver a complete full-stack event ticketing platform in Golang, Angular, and PostgreSQL.
2. Provide event organizers with online registration, document upload, event management, ticket category management, entrance verification, and isolated sales dashboards.
3. Provide administrators with user management, organizer/event approval and suspension workflows, configurable commission management, transaction monitoring, and audit logs.
4. Enable customers to browse approved events, temporarily reserve tickets, pay via SkyPay, and view/download electronic tickets.
5. Prevent ticket overselling and capacity violations under concurrent load through PostgreSQL transactions and row-level locking.
6. Verify all payments server-side with SkyPay before confirming orders, recording commissions, or issuing tickets.
7. Provide all 8 SRS financial and operational reports with date filtering and PDF/Excel export.

### 2.2 In-Scope Modules `[SRS]`
| Module | Scope Summary |
|---|---|
| Authentication & Sessions | Registration, login, JWT access tokens, revocable refresh tokens, password hashing |
| User Management | Profile retrieval, admin user listing and account activation/deactivation |
| Organizer Management | Organization profile submission, document uploads, admin approval/rejection |
| Event Management | 12-field event registration, legal docs & promotional images, review/corrections/suspension |
| Event Discovery | Public browsing, keyword search, filter by category, date range, and location |
| Ticket & Inventory Management | Categories (Normal, VIP, VVIP, custom), package benefits, pricing, capacity & availability |
| Reservation Management | Atomic temporary holds, explicit cancellation, background expiration sweeper |
| Order & Payment Management | Checkout orders, SkyPay integration, callbacks/webhooks, server verification, idempotency |
| Electronic Tickets | Unique ticket numbers, HMAC-signed QR codes, HTML view, PDF download, entrance check-in |
| Commission Management | Global/Organizer/Event rates, precedence calculation, immutable historical snapshots |
| Dashboards | Dedicated Organizer Dashboard (§4.8) and Admin Dashboard (§4.9) |
| Notifications | In-app notifications for approvals, rejections, corrections, suspensions, purchases |
| Reporting & Exports | All 8 SRS reports with date filtering and JSON/PDF/Excel export |
| Audit Logging | Immutable trail of administrative and financial events |

### 2.3 Explicit Scope Exclusions `[Assumption]`
Unless added in a future phase, the following are outside the project scope:
- Native iOS/Android mobile apps or offline hardware barcode scanners (entrance verification is served via the Organizer Angular portal).
- Interactive venue seat-map editors / assigned seat selection.
- Peer-to-peer ticket resale or transfer marketplace.
- Automated bank/mobile-money disbursement payouts to organizers (the platform calculates and reports net organizer earnings; actual disbursement occurs externally).
- Automated financial refunds via external gateway APIs (refund-required cases are flagged and tracked for administrative resolution).

---

## 3. SYSTEM ACTORS AND PERMISSIONS

### 3.1 System Roles `[SRS §3]`
1. **System Administrator (`ADMIN`):** Supervises the platform, manages users, approves/rejects organizers, approves/rejects/requests corrections/suspends events, configures commission rules, monitors transactions, views audit logs, and exports system reports.
2. **Event Organizer (`ORGANIZER`):** Registers organization profile and documents; once `APPROVED`, creates/manages events, uploads legal documents and promotional images, defines ticket categories/packages, monitors own sales/financials, verifies attendee tickets, and exports own event reports.
3. **Customer (`CUSTOMER`):** Browses approved events, reserves and purchases tickets via SkyPay, views orders, and views/downloads purchased electronic tickets.
4. **SkyPay Gateway (External Actor):** Processes payments, returns callbacks/webhooks, and answers server-to-server verification queries.

### 3.2 Role-Based Permission Matrix

| Capability | Public | Customer | Organizer (Pending/Rejected) | Organizer (Approved) | Admin |
|---|:---:|:---:|:---:|:---:|:---:|
| Browse / search / filter `APPROVED` events | Yes | Yes | Yes | Yes | Yes |
| Register Customer or Organizer account | Yes | — | — | — | — |
| Manage own profile & notifications | — | Yes | Yes | Yes | Yes |
| Submit / update organizer profile & docs | — | — | Yes | Yes | — |
| Create / edit / submit events & ticket categories | — | — | **No** | **Own only** | — |
| Verify ticket QR / ticket number at entrance | — | — | No | **Own events** | Yes |
| View Organizer Dashboard & own reports | — | — | No | **Own only** | — |
| Reserve tickets, checkout, pay via SkyPay | — | Yes | No | No | No |
| View own orders & view/download own tickets | — | **Own only** | No | No | No |
| Manage users (list, activate/deactivate) & resolve refund-required orders | — | No | No | No | Yes |
| Approve / reject organizers | — | No | No | No | Yes |
| Approve / reject / request corrections / suspend events | — | No | No | No | Yes |
| Configure commission rules | — | No | No | No | Yes |
| View Admin Dashboard, system reports & audit logs | — | No | No | No | Yes |

All permissions and resource ownership predicates (`organizer_id = auth_organizer_id`, `customer_id = auth_user_id`) **must** be enforced on the Go backend.

---

## 4. FUNCTIONAL REQUIREMENTS

### FR-01: User Registration and Authentication `[SRS §§3, 6.1]`
- **Actor:** Public User, Authenticated User
- **Expected Behavior:** Users register as `CUSTOMER` or `ORGANIZER` (admin accounts are seeded/provisioned, never self-registered), log in with email and password, refresh expired access tokens via revocable refresh token cookies, and log out.
- **Business Rules:** Passwords hashed with `bcrypt` (cost >= 12, password length validated 8–72 bytes to respect bcrypt's 72-byte input bound); inactive users (`is_active = FALSE`) cannot authenticate or refresh tokens; `JWTAuth` checks `users.is_active` and `users.token_version` (`tv` claim) on authenticated requests so deactivated users lose API access immediately; emails are unique (case-insensitive, stored canonical lowercase).
- **Acceptance Criteria:**
  - `POST /api/v1/auth/register` creates a user with hashed password and returns `201` (rejecting `ADMIN` role self-registration with `400`/`403` and duplicate emails with `409`).
  - `POST /api/v1/auth/login` validates credentials, issues a 15-minute JWT access token (including `tv` claim) + `HttpOnly` refresh token cookie (persisted as SHA-256 hash with a new session `family_id` in `refresh_tokens`), and returns `401` on invalid credentials or `403` on deactivated accounts.
  - `POST /api/v1/auth/refresh` rotates the refresh token within the same `family_id`, marks the old token `ROTATED`, and upon detecting reuse of an already-rotated token revokes the entire `family_id` and rejects with `401`.
  - `POST /api/v1/auth/logout` revokes all active tokens in the cookie's `family_id` (`revoke_reason = 'LOGOUT'`) and clears the cookie.

### FR-02: Administrative User Management `[SRS §3]`
- **Actor:** System Administrator
- **Expected Behavior:** Administrators list, search, filter (by role and active status), inspect, and activate/deactivate user accounts.
- **Business Rules:** Admins cannot deactivate their own currently authenticated account; deactivating a user (`is_active = false`) increments `users.token_version` (immediately invalidating all existing JWT access tokens), revokes all active `refresh_tokens` (`revoke_reason = 'USER_DEACTIVATED'`), blocks login/refresh, and writes an `audit_logs` entry. Reactivating (`is_active = true`) restores login capability without re-enabling pre-deactivation access or refresh tokens.
- **Acceptance Criteria:**
  - `GET /api/v1/admin/users` returns paginated users filterable by `role`, `is_active`, and `q` (name/email).
  - `PATCH /api/v1/admin/users/:id/status` updates `is_active`, increments `token_version` and revokes active `refresh_tokens` when set to `false`, immediately blocks existing access tokens (`401`/`403`), and writes an `audit_logs` record.

### FR-03: Organizer Registration and Document Submission `[SRS §§3, 4.1]`
- **Actor:** Event Organizer
- **Expected Behavior:** Registered organizer users submit organization details (`organization_name`, `organization_type`, `registration_number`, `contact_email`, `contact_phone`, `address`) and upload legal/supporting documents.
- **Business Rules:** One organizer profile per user (`UNIQUE user_id`); initial `approval_status` is `PENDING`; rejected organizers may update profile/documents and resubmit (`PENDING`).
- **Acceptance Criteria:**
  - `POST /api/v1/organizers` creates `organizer_profiles` (`PENDING`); duplicate profile creation returns `409`.
  - `POST /api/v1/organizers/me/documents` validates file MIME + magic bytes (`PDF/JPEG/PNG`, <= 10 MB), stores safely outside webroot, and saves metadata in `organizer_documents`.
  - Private documents are downloadable only by the owning organizer or an `ADMIN`.

### FR-04: Administrative Organizer Review and Notification `[SRS §4.1]`
- **Actor:** System Administrator
- **Expected Behavior:** Administrators list organizer applications (filterable by `approval_status`), review organization info and uploaded documents, and approve or reject registrations.
- **Business Rules:** Rejection requires a non-empty `rejection_reason`; only `APPROVED` organizers can create/manage events; every review creates an `audit_logs` entry and a `notifications` record for the organizer.
- **Acceptance Criteria:**
  - `PATCH /api/v1/admin/organizers/:id/approve` sets `approval_status = 'APPROVED'`, `reviewed_by`, `reviewed_at`, logs audit entry, and creates an organizer notification.
  - `PATCH /api/v1/admin/organizers/:id/reject` requires `reason`, sets `approval_status = 'REJECTED'`, logs audit entry, and notifies the organizer.

### FR-05: Event Registration, Media, and Ticket Category Management `[SRS §§4.2, 4.5]`
- **Actor:** Approved Event Organizer
- **Expected Behavior:** Approved organizers create and manage events containing all 12 required SRS fields: Event Name, Event Category (`CONCERT`, `FESTIVAL`, `EXHIBITION`, `SPORTS`, `CONFERENCE`, `OTHER`), Description, Event Date (`start_date`, plus optional `end_date`), Location, Total Attendance Capacity, Legal Documents, Promotional Images, and Ticket Categories (`Normal`, `VIP`, `VVIP`, or custom) with Ticket Package description/benefits, Ticket Price, and Ticket Quantity.
- **Business Rules:**
  - Unapproved organizers (`PENDING`/`REJECTED`) receive `403` on all event creation/management endpoints (`BR-01`).
  - `SUM(ticket_categories.total_quantity)` for an event must never exceed `events.capacity` (`BR-03`).
  - Regardless of status, `ticket_categories.total_quantity` can never be reduced below `sold_quantity + reserved_quantity`, and `events.capacity` can never be reduced below `SUM(ticket_categories.total_quantity)`.
  - Physical deletion of a ticket category (`DELETE`) is allowed **only** if it has zero historical references in `reservation_items` and `order_items`; categories with historical references must use soft deactivation (`is_active = FALSE`) and may reduce `total_quantity` down to `sold_quantity + reserved_quantity` (including `0` when inactive and unsold) to release unused capacity (`[Tech-Decision]`).
  - Once `PENDING_REVIEW`, edits are blocked (`409`) until reviewed. Once `APPROVED` and `sold_quantity + reserved_quantity > 0`, organizers cannot alter prices of categories with sales/holds and cannot alter core verified fields (`name`, `category`, `start_date`, `location`, `capacity`) without administrative re-approval (`[Assumption]`; exact re-approval scope tracked as `[Open-Question]`).
- **Acceptance Criteria:**
  - Creating/updating/deleting ticket categories or updating `events.capacity` executes under `READ COMMITTED`, locks the parent `events` row first (`SELECT ... FOR UPDATE`), enforces `SUM(total_quantity) <= events.capacity` (backed by DB trigger), and returns `409` if exceeded.
  - Inactive categories (`is_active = FALSE`) cannot accept new reservations and are hidden from public listings while remaining joinable in historical orders, tickets, and reports.
  - Event legal documents (`PDF/JPEG/PNG`, <= 10 MB) are private (owner + admin only); event promotional images (`JPEG/PNG/WEBP`, <= 5 MB, max 5 per event, single `is_primary`) are publicly readable once the event is `APPROVED`.

### FR-06: Event Submission, Verification, Approval, and Suspension `[SRS §4.3]`
- **Actor:** Event Organizer (submit), System Administrator (review/suspend/unsuspend)
- **Expected Behavior:** Organizers submit complete `DRAFT` or `CHANGES_REQUESTED` events for review (`PENDING_REVIEW`). Administrators inspect details and legal docs and either approve (`APPROVED`, making the event immediately publicly available for ticket sales), reject (`REJECTED`), or request corrections (`CHANGES_REQUESTED`). Administrators may suspend (`SUSPENDED`) an `APPROVED` event when necessary and reinstate (`APPROVED`) it if resolved (`[SRS §4.3]`; permanent event cancellation is not specified in the original SRS and is tracked as `[Open-Question]`).
- **Business Rules:**
  - Submission requires at least 1 active ticket category and at least 1 uploaded legal document (`[Assumption]`).
  - Every admin review/suspension/reinstatement writes `audit_logs` and sends a `notifications` record to the organizer (`[SRS §4.3]`).
  - **Suspension (`APPROVED -> SUSPENDED`):** Immediately blocks new reservations/orders/payments, cancels `ACTIVE` reservations (`reserved_quantity` released) and `PENDING` orders, transitions `VALID` tickets on `CONFIRMED` orders to `SUSPENDED` (leaving `USED` and `CANCELLED` tickets untouched), and notifies the organizer and affected ticket holders (`[Assumption]`).
  - **Reinstatement (`SUSPENDED -> APPROVED`):** Restores ONLY `SUSPENDED` tickets whose parent `orders.status = 'CONFIRMED'` (never restoring `USED`, `CANCELLED`, or refunded/unresolved `REFUND_REQUIRED` orders) (`[Tech-Decision]`).
- **Acceptance Criteria:**
  - `POST /api/v1/events/:id/submit` transitions `DRAFT`/`CHANGES_REQUESTED` -> `PENDING_REVIEW`.
  - Admin endpoints `approve`, `reject`, `request-changes`, `suspend`, and `unsuspend` enforce valid state transitions, require comments/reasons for non-approval actions, update `events` and affected tickets/reservations atomically, log to `audit_logs`, and create notifications.

### FR-07: Customer Event Discovery, Search, and Filtering `[SRS §4.4]`
- **Actor:** Public User / Customer
- **Expected Behavior:** Users browse `APPROVED` events (excluding `DRAFT`, `PENDING_REVIEW`, `REJECTED`, `CHANGES_REQUESTED`, `SUSPENDED`), search by text (`name`/`description`/`location`), and filter by `category`, `date_from`/`date_to`, and `location`, with pagination. Users view full event details, primary/gallery images, and active ticket categories with real-time `available_quantity`.
- **Business Rules:** Private `event_documents` are never exposed in public responses; `available_quantity` is computed server-side (`total_quantity - sold_quantity - reserved_quantity`).
- **Acceptance Criteria:**
  - `GET /api/v1/events` returns only `APPROVED` events matching query filters (`q` case-insensitive match on name/description/location, `category`, inclusive `date_from`/`date_to` on `start_date`, `location`) with pagination metadata (`page`, `limit`, `total`, `total_pages`), never returning `DRAFT`, `PENDING_REVIEW`, `CHANGES_REQUESTED`, `REJECTED`, or `SUSPENDED` events.
  - `GET /api/v1/events/:id` returns `404` if the event does not exist or is not `APPROVED`, excludes `event_documents`, and computes `available_quantity = total_quantity - sold_quantity - reserved_quantity` server-side.

### FR-08: Ticket Inventory and Capacity Management `[SRS §4.5]`
- **Actor:** System (Inventory Engine)
- **Expected Behavior:** Tracks `total_quantity`, `sold_quantity`, and `reserved_quantity` per ticket category, computes `available_quantity`, enforces `sold_quantity + reserved_quantity <= total_quantity`, and enforces `SUM(total_quantity) <= events.capacity`.
- **Business Rules:** All inventory mutations run inside PostgreSQL transactions using deterministic lock ordering (ascending `ticket_category_id`) and conditional atomic updates or `SELECT ... FOR UPDATE`.
- **Acceptance Criteria:** Under 50 concurrent reservation requests for 10 available tickets, exactly 10 tickets are reserved and 40 tickets' worth of requests fail cleanly with `409 Conflict` (`INSUFFICIENT_INVENTORY`); `sold + reserved <= total_quantity` holds 100% of the time.

### FR-09: Temporary Ticket Reservations and Expiration `[SRS §4.5]`
- **Actor:** Customer, Background Expiration Worker
- **Expected Behavior:** Customer selects one or more ticket categories and quantities for an `APPROVED` upcoming event. Backend atomically reserves stock and creates an `ACTIVE` reservation with `expires_at = NOW() + RESERVATION_TTL_MINUTES` (default 10 minutes, `[Assumption]`). Customers may explicitly cancel an `ACTIVE` reservation, and a background worker periodically expires overdue `ACTIVE` reservations using `FOR UPDATE SKIP LOCKED`, returning `reserved_quantity` to available inventory.
- **Business Rules:** An `ACTIVE` reservation is released immediately if explicitly cancelled, if payment fails/cancels (`FR-11`), or if `expires_at` elapses (`BR-04`, `BR-12`).
- **Acceptance Criteria:**
  - `POST /api/v1/reservations` atomically increments `reserved_quantity`, snapshots `unit_price`, and returns `201` with `expires_at`.
  - Background sweeper releases expired holds exactly once without double-decrementing `reserved_quantity`.

### FR-10: Order Creation and Checkout Management `[SRS §§4.4, 4.5]`
- **Actor:** Customer
- **Expected Behavior:** Customer converts an `ACTIVE`, non-expired reservation into a `PENDING` order (`POST /api/v1/reservations/:id/checkout`). Backend computes `total_amount` from `reservation_items` and sets `currency`. Customers can view their order list and order details.
- **Business Rules:** One reservation maps to at most one order (`UNIQUE reservation_id`); an `EXPIRED` or `CANCELLED` reservation cannot be checked out; customers can view only their own orders; if an unpaid `PENDING` order's reservation expires, the expiry sweeper marks both `reservations.status = 'EXPIRED'` and `orders.status = 'EXPIRED'` while releasing `reserved_quantity`.
- **Acceptance Criteria:**
  - `POST /api/v1/reservations/:id/checkout` verifies ownership, `status = 'ACTIVE'`, and `expires_at > NOW()`, creates `orders` (`PENDING`) + `order_items`, and returns `201`.
  - `GET /api/v1/orders` and `GET /api/v1/orders/:id` enforce `customer_id = auth_user_id`.

### FR-11: SkyPay Payment Processing and Verification `[SRS §4.6]`
- **Actor:** Customer, SkyPay Gateway, System Administrator, System Backend
- **Expected Behavior:**
  1. **Payment Initiation:** Customer initiates payment (`POST /api/v1/payments`) for a `PENDING` order whose event is `APPROVED` and whose reservation is `ACTIVE` and unexpired (`expires_at > NOW()`) with an `Idempotency-Key`. If an in-flight payment (`INITIATING`, `PENDING`, or `INITIATION_UNKNOWN`) already exists for that order, the backend returns the existing `PENDING` session (if same `idempotency_key`) or rejects with `409 Conflict` (`PAYMENT_ALREADY_IN_PROGRESS`). Otherwise it persists a `payments` row (`status = 'INITIATING'`, unique `payment_reference`, `currency`) *before* calling `PaymentGateway.InitiatePayment(...)`:
     - On 2xx gateway response: updates `payments.status = 'PENDING'`, saves `provider_reference`, and returns `201 {payment, checkout_url}`.
     - On explicit gateway rejection (e.g., 4xx): updates `payments.status = 'FAILED'`, marks order/reservation `FAILED`/`CANCELLED`, and releases `reserved_quantity` immediately (`BR-07`).
     - On network timeout / ambiguous gateway failure: marks `payments.status = 'INITIATION_UNKNOWN'` (does **not** falsely classify as failed or release reservation) and returns `502`/`504` with `payment_reference` for reconciliation via `POST /api/v1/payments/:id/verify` (`[Tech-Decision]`).
  2. **Notification & Verification:** SkyPay notifies the backend via callback/webhook (`POST /api/v1/payments/skypay/callback`), and/or the client/admin triggers explicit reconciliation (`POST /api/v1/payments/:id/verify`; read-only checks use `GET /api/v1/payments/:id`).
  3. **Authoritative Fulfillment (`TX2` / `TX3`):** Backend validates callback authenticity (constant-time signature check), performs a **mandatory server-to-server status query** with SkyPay, verifies `amount`, `currency`, and `payment_reference`, and runs an atomic PostgreSQL transaction locking `events -> orders -> payments -> reservations -> ticket_categories` (ASC UUID):
     - **`SUCCESS`:**
       - If `orders.status == 'CONFIRMED'`: return idempotent `200`.
       - **If `events.status != 'APPROVED'` (e.g., `SUSPENDED`):** Prohibit ticket fulfillment (`NO` inventory decrement, `NO` `commission_records`, `NO` `tickets`). Persist `payments.status = 'SUCCESS'`, set `orders.status = 'REFUND_REQUIRED'` (and release `reserved_quantity` / mark `ACTIVE` reservation `CANCELLED` if still `ACTIVE`), log `audit_logs`, and notify `ADMIN` and `CUSTOMER` (`[Tech-Decision]`).
       - **If `events.status == 'APPROVED'` and `reservation.status == 'ACTIVE'`:** Convert `reserved_quantity -> sold_quantity`, confirm order & reservation, create `commission_records`, generate `tickets`, log audit, and notify customer.
       - **If `events.status == 'APPROVED'` and `reservation.status == 'EXPIRED'` (late webhook on `PENDING`/`EXPIRED` order):** Check unallocated stock (`available >= qty`); if sufficient, increment `sold_quantity`, confirm order & reservation, and fulfill normally; if sold out, save `payments.status = 'SUCCESS'`, set `orders.status = 'REFUND_REQUIRED'`, log audit, and notify admin + customer without overselling (`[Assumption]`).
     - **`FAILED` / `CANCELLED`:** Update `payments.status`, mark order & reservation `FAILED`/`CANCELLED`, and release `reserved_quantity` immediately (`[SRS §4.5]`).
     - **`PENDING`:** Keep awaiting confirmation until resolved or reservation expires.
  4. **Administrative Refund Resolution (`[Assumption]` / `[Open-Question]`):** Admins list `REFUND_REQUIRED` orders (`GET /api/v1/admin/orders?status=REFUND_REQUIRED`) and, after offline/manual settlement, record resolution (`POST /api/v1/admin/orders/:id/resolve-refund`), transitioning `orders.status` `REFUND_REQUIRED -> REFUNDED`, cancelling any associated `tickets` (`CANCELLED`), writing `audit_logs`, and notifying the customer. (Automated refunds and multi-step customer refund workflows are excluded unless confirmed under `UR-09`.)
- **Acceptance Criteria:**
  - Duplicate callbacks for the same `provider_reference` or `order_id` never produce duplicate `SUCCESS` payments, duplicate `commission_records`, or duplicate `tickets` (enforced by partial unique indexes + row locks).
  - Verified `SUCCESS` payments arriving for a `SUSPENDED` event never issue `VALID` tickets and always transition the order to `REFUND_REQUIRED`.
  - Tampered amounts/currencies or unverified frontend redirects never confirm an order.

### FR-12: Electronic Ticket Issuance, Viewing, PDF Download, and Entrance Check-In `[SRS §§4.4, 4.5]`
- **Actor:** System (issuance), Customer (view/download), Organizer/Admin (entrance verification)
- **Expected Behavior:** Upon verified payment confirmation, the backend creates exactly `order_items.quantity` rows in `tickets`, each with a non-sequential `crypto/rand` `ticket_number`, `ticket_sequence`, versioned HMAC-SHA256 signed `qr_payload` (`v1.<ticket_number>.<hmac>`), and `qr_token_hash` (SHA-256). Customers view their tickets and download a formatted PDF containing event metadata, `ticket_number`, and the rendered QR code. Organizers verify a ticket's `qr_payload` or `ticket_number` at the event entrance via the Organizer portal, verifying that the event is `APPROVED` and the ticket is `VALID`, then transitioning `VALID -> USED` and setting `checked_in_at`.
- **Business Rules:** Tickets are issued strictly inside the verified-payment transaction (`BR-05`); `USED`, `CANCELLED`, and `SUSPENDED` tickets—as well as tickets for `SUSPENDED` events—fail entrance check-in with clear status reasons; `QR_HMAC_SECRET` never leaves the backend and supports key-version rotation (`QR_HMAC_SECRETS`).
- **Acceptance Criteria:**
  - `GET /api/v1/my-tickets` returns customer's paginated tickets; `GET /api/v1/my-tickets/:id` returns single ticket details and `qr_payload` strictly for the owning customer; `GET /api/v1/my-tickets/:id/download` streams a valid `application/pdf` with embedded QR image.
  - `POST /api/v1/organizer/events/:id/tickets/verify` validates event status (`APPROVED`), ticket ownership to the event, and constant-time HMAC signature (`hmac.Equal`, supporting configured rotated key versions), rejects tampered payloads (`400`/`403`), cross-event tickets (`404`/`409`), or `SUSPENDED`/`CANCELLED` tickets (`409`), sets `status = 'USED'` and `checked_in_at = NOW()` atomically (`WHERE status = 'VALID'`), and rejects double-scans with `409 Conflict`.

### FR-13: Commission Configuration and Financial Calculation `[SRS §4.7]`
- **Actor:** System Administrator, System Backend
- **Expected Behavior:** Administrators configure commission percentage rules at `GLOBAL`, `ORGANIZER`, or `EVENT` scope. On every verified successful payment, the backend resolves the effective rule (`EVENT > ORGANIZER > GLOBAL`, `[Assumption]`) and inserts an immutable `commission_records` snapshot (`gross_amount`, `commission_rate`, `commission_amount`, `organizer_net_amount`).
- **Business Rules:** A default `GLOBAL` rule is seeded on startup (`0.00%` or configured startup value) and cannot be deactivated without replacement; modifying rules never mutates existing `commission_records` (`BR-09`).
- **Acceptance Criteria:**
  - `POST /api/v1/admin/commission-rules` validates `0 <= rate <= 100`, enforces scope target FKs and single active rule per target, and writes `audit_logs`.
  - Confirmed orders always have exactly one `commission_records` row where `commission_amount + organizer_net_amount == gross_amount` (rounded consistently to 2 decimals via half-up rounding).

### FR-14: Event Organizer Dashboard `[SRS §4.8]`
- **Actor:** Approved Event Organizer
- **Expected Behavior:** Provides an isolated summary of the organizer's own business metrics: total registered events, approved events, pending events, rejected/changes-requested events, total tickets sold, total tickets available, successful transactions count, total gross sales revenue, total platform commission deductions, net organizer revenue, ticket sales by category, recent transaction history, and per-event performance summary.
- **Acceptance Criteria:** `GET /api/v1/organizer/dashboard` returns exclusively records belonging to `auth_organizer_id`; cross-organizer data never appears.

### FR-15: System Administrator Dashboard `[SRS §4.9]`
- **Actor:** System Administrator
- **Expected Behavior:** Provides platform-wide metrics: total registered organizers, pending organizer approvals, total registered events, pending event approvals, approved events, rejected events, suspended events, total customers, total tickets sold, successful payments count, failed payments count, total transaction volume, total platform commission, and top organizer/event performance summaries.
- **Acceptance Criteria:** `GET /api/v1/admin/dashboard` returns accurate aggregated KPIs restricted strictly to `ADMIN` role (`403` otherwise).

### FR-16: Notifications `[SRS §§4.1, 4.3]`
- **Actor:** Authenticated Users (Admin, Organizer, Customer)
- **Expected Behavior:** In-app notifications are generated for organizer registration approval/rejection, event approval/rejection/corrections/suspension, and ticket purchase confirmation. Users can list notifications, view unread count, and mark notifications read.
- **Acceptance Criteria:** `GET /api/v1/notifications` returns paginated user-scoped notifications plus `unread_count`; `PATCH /api/v1/notifications/:id/read` marks owned notification read (returning `403`/`404` for other users' notifications).

### FR-17: Reporting with Date Filtering and PDF/Excel Export `[SRS §§5, 7]`
- **Actor:** System Administrator (all 8 reports, platform-wide) and Approved Organizer (applicable reports scoped to own events/sales)
- **Expected Behavior:** Supports all 8 SRS reports with `from` and `to` date filters and `format=json | pdf | xlsx`:
  1. **Organizer Report** *(Admin)* — Organizer registration, approval status, and activity summary.
  2. **Event Report** *(Admin / Organizer own)* — Event registration, review status, capacity, and dates.
  3. **Ticket Sales Report** *(Admin / Organizer own)* — Tickets sold grouped by event and ticket category.
  4. **Transaction Report** *(Admin / Organizer own)* — Successful, failed, pending, and cancelled payment transactions.
  5. **Revenue Report** *(Admin / Organizer own)* — Gross revenue, commission deductions, and net organizer revenue.
  6. **Commission Report** *(Admin / Organizer own)* — Platform and per-organizer/event commission calculations.
  7. **Ticket Availability Report** *(Admin / Organizer own)* — Total, sold, reserved, and available tickets by event/category.
  8. **Event Performance Report** *(Admin / Organizer own)* — Sales rate (`sold / capacity`), check-in attendance (`used / sold`), and revenue per event.
- **Acceptance Criteria:** Every report endpoint filters accurately by date range, restricts organizers strictly to `organizer_id = auth_organizer_id` (returning `403` for Admin-only Organizer Report), and produces valid downloadable `.pdf` (`application/pdf`) and `.xlsx` (`application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`) files.

### FR-18: Audit Logging `[SRS §6.1]`
- **Actor:** System Backend (write), System Administrator (read)
- **Expected Behavior:** Automatically records `audit_logs` inside the originating transaction for: user status changes, organizer approvals/rejections, event approvals/rejections/corrections/suspensions, commission rule changes, payment confirmations/refund flags, and ticket cancellations.
- **Acceptance Criteria:** `GET /api/v1/admin/audit-logs` supports filtering by `entity_type`, `action`, `user_id`, and date range with pagination.

---

## 5. NON-FUNCTIONAL REQUIREMENTS

| Category | Requirement | Source |
|---|---|---|
| **Security** | `bcrypt` password hashing (cost >= 12); JWT access tokens + hashed revocable refresh tokens; RBAC + resource ownership enforcement; backend validation (`go-playground/validator`); parameterized SQL; XSS (CSP + Angular sanitization); CSRF (SameSite cookies + Origin/CSRF guard on refresh); HTTPS + HSTS in prod; rate limiting on sensitive endpoints; magic-byte + size upload validation; encrypted/HMAC QR payloads; SkyPay webhook & server verification; audit logs. | [SRS §6.1] |
| **Performance & Scalability** | Explicit PostgreSQL indexes on all query/filter/join paths; mandatory pagination (`page`, `limit`, max 100); Angular lazy-loaded feature routes; stateless Go API horizontally scalable behind shared PostgreSQL (`SKIP LOCKED` safe across multiple instances). | [SRS §6.2] |
| **Concurrency & Integrity** | Atomic PostgreSQL transactions (`TransactionManager`); deterministic lock ordering; conditional atomic inventory updates; `events.capacity` lock + trigger; partial unique indexes preventing double payments/tickets; `ON DELETE RESTRICT` on financial tables. | [SRS §§6.2, 6.3] |
| **Reliability & Observability** | Structured JSON logging (`log/slog`) with `request_id`; unified error response envelope; graceful shutdown for HTTP server and expiration worker; documented PostgreSQL `pg_dump` backup and restore procedure. | [SRS §6.3] |
| **API & Maintainability** | Clean Go modular monolith (`Handler -> Service -> Repository`); Swagger/OpenAPI 3/2 docs (`swaggo`); versioned SQL migrations (`golang-migrate`, never `AutoMigrate` in prod); Git version control. | [SRS §§7, 8] |

---

## 6. BUSINESS RULES

| ID | Rule | Source |
|---|---|---|
| **BR-01** | Only `APPROVED` organizers may create, edit, or submit events (`FR-05`). | [SRS §§4.1, 4.2] |
| **BR-02** | Only `APPROVED` (and non-`SUSPENDED`) events are publicly visible and purchasable; reservations cannot be created for events whose `start_date` has already passed (`start_date > NOW()`). | [SRS §4.3] |
| **BR-03** | Category `sold + reserved` must never exceed `total_quantity`, and `SUM(total_quantity)` across an event's categories must never exceed `events.capacity`. | [SRS §4.5] |
| **BR-04** | Reservations expire after `RESERVATION_TTL_MINUTES` (default 10 min `[Assumption]`), releasing `reserved_quantity`. | [SRS §4.5] |
| **BR-05** | Payment confirmation and ticket issuance depend strictly on server-side verified SkyPay confirmation, never browser redirects. | [SRS §4.6] |
| **BR-06** | Duplicate callbacks or retries must never create duplicate `SUCCESS` payments, duplicate `commission_records`, or duplicate `tickets`. | [SRS §§4.5, 4.6] |
| **BR-07** | Payment failure or explicit cancellation immediately releases `reserved_quantity` (`FR-11`). | [SRS §4.5] |
| **BR-08** | Organizers may access only their own events, documents, sales, tickets, and financial reports. | [SRS §§4.8, 6.1] |
| **BR-09** | Commission precedence is `EVENT > ORGANIZER > GLOBAL` (`[Assumption]`); historical `commission_records` are immutable. | [SRS §4.7] |
| **BR-10** | Every issued electronic ticket has a globally unique `ticket_number` and verifiable HMAC-signed QR payload (`BR` / `SRS §4.4`). | [SRS §4.4] |
| **BR-11** | Financial, order, payment, commission, and ticket records must never be hard-deleted (`ON DELETE RESTRICT`). | [SRS §6.3] |

---

## 7. COMPLETE BUSINESS WORKFLOWS

### 7.1 Organizer Registration & Approval Workflow
```text
Register (ORGANIZER) -> Submit Profile & Docs (PENDING) -> Admin Reviews Docs
   ├── Approve -> approval_status = APPROVED -> Audit Log + Notification -> Can Create Events
   └── Reject (reason) -> approval_status = REJECTED -> Audit Log + Notification -> May Update & Resubmit
```

### 7.2 Event Lifecycle State Machine
```text
[Organizer: DRAFT] --submit--> [PENDING_REVIEW]
                                   ├── Admin: Approve ---------> [APPROVED] (Live for public browsing & sales)
                                   │                                 ├── Admin: Suspend (reason) --> [SUSPENDED]
                                   │                                 └── Admin: Unsuspend/Re-approve -> [APPROVED]
                                   ├── Admin: Request Changes -> [CHANGES_REQUESTED] --edit & resubmit--> [PENDING_REVIEW]
                                   └── Admin: Reject (reason) -> [REJECTED] (Terminal)
```
*(Every Admin transition writes `audit_logs` and creates a `notifications` row for the organizer.)*

### 7.3 Reservation, Checkout, SkyPay Verification & Ticket Issuance Workflow
```text
Customer selects categories/qty (Event must be APPROVED and start_date > NOW())
   -> TX1 (Lock: Events [shared/check] -> Categories ASC UUID):
           Verify available >= qty -> reserved_quantity += qty
           Create Reservation (ACTIVE, expires_at) + ReservationItems
   -> Checkout: Verify Reservation ACTIVE & unexpired -> Create Order (PENDING) + OrderItems
   -> Initiate Payment (POST /payments):
        Verify Event APPROVED, Reservation ACTIVE & unexpired, no in-flight Payment
        Persist Payment (INITIATING, payment_reference, idempotency_key) BEFORE HTTP call
        Call SkyPay InitiatePayment(...)
        ├── 2xx + provider_reference -> Payment=PENDING -> Return checkout_url
        ├── 4xx deterministic rejection -> TX3: Payment=FAILED, Order=FAILED, release reserved_quantity
        └── Timeout / ambiguous error -> Payment=INITIATION_UNKNOWN (preserve hold; reconcile via POST /payments/:id/verify)
   -> SkyPay Callback (POST /payments/skypay/callback) or Verify Action (POST /payments/:id/verify):
        Backend verifies webhook signature (hmac.Equal) & calls SkyPay Verify API (status, amount, currency, payment_reference)
        ├── VERIFIED SUCCESS -> TX2 (Lock order: Events -> Orders -> Payments -> Reservations -> Categories ASC UUID):
        │      If Order already CONFIRMED -> return 200 (idempotent)
        │      If Events.status != APPROVED (e.g. SUSPENDED):
        │         Payment=SUCCESS, Order=REFUND_REQUIRED (release ACTIVE Reservation if any)
        │         NO ticket issuance, NO commission_records, Audit + Notify Admin & Customer
        │      Else If Reservation ACTIVE:
        │         reserved -= qty, sold += qty, Reservation=CONFIRMED
        │      Else If Reservation EXPIRED (late webhook on PENDING/EXPIRED Order):
        │         If available >= qty: sold += qty, Reservation=CONFIRMED
        │         Else: Order=REFUND_REQUIRED, Payment=SUCCESS, Audit + Notify Admin & Customer (NO oversell)
        │      If fulfilled: Order=CONFIRMED, Payment=SUCCESS, Insert CommissionRecord (with currency),
        │                    Generate N Tickets (crypto/rand ticket_number + v1 HMAC-SHA256 qr_payload),
        │                    Audit + Notify Customer
        └── VERIFIED FAILED / CANCELLED -> TX3 (Lock order: Events -> Orders -> Payments -> Reservations -> Categories ASC UUID):
               Payment=FAILED/CANCELLED, Order=FAILED/CANCELLED
               If Reservation ACTIVE: reserved -= qty, Reservation=CANCELLED
   -> Expiry Sweeper (ticker + graceful ctx shutdown, FOR UPDATE SKIP LOCKED):
        Lock expired ACTIVE Reservations -> Lock Categories ASC UUID -> reserved -= qty
        Reservation=EXPIRED; if linked Order is PENDING -> Order=EXPIRED
```

### 7.4 Entity State Transition Tables & Refund Lifecycle
| Entity | State | Permitted Next States | Trigger / Guard |
|---|---|---|---|
| **Event** | `DRAFT` | `PENDING_REVIEW` | Organizer submits (`>= 1` active category & `>= 1` legal doc) |
| **Event** | `PENDING_REVIEW` | `APPROVED`, `CHANGES_REQUESTED`, `REJECTED` | Admin review (`APPROVED` sets `published_at`) |
| **Event** | `CHANGES_REQUESTED` | `PENDING_REVIEW` | Organizer edits & resubmits |
| **Event** | `APPROVED` | `SUSPENDED` | Admin suspends: cancels `ACTIVE` holds/`PENDING` orders; `VALID` tickets -> `SUSPENDED` |
| **Event** | `SUSPENDED` | `APPROVED` | Admin reinstates: restores ONLY `SUSPENDED` tickets on `CONFIRMED` orders (never `USED`/`CANCELLED`/`REFUNDED`) |
| **Reservation** | `ACTIVE` | `CONFIRMED`, `CANCELLED`, `EXPIRED` | `CONFIRMED` on `TX2`; `CANCELLED` on user cancel/`TX3`/suspension; `EXPIRED` by sweeper |
| **Order** | `PENDING` | `CONFIRMED`, `FAILED`, `CANCELLED`, `EXPIRED`, `REFUND_REQUIRED` | `REFUND_REQUIRED` if `SUCCESS` arrives after expiry sold out or after event suspension |
| **Order** | `EXPIRED` | `CONFIRMED`, `REFUND_REQUIRED` | Late `SUCCESS` webhook: `CONFIRMED` if event `APPROVED` & stock available, else `REFUND_REQUIRED` |
| **Order** | `CONFIRMED` | `REFUND_REQUIRED` | Admin flags order for manual refund (e.g., unresolved event suspension) |
| **Order** | `REFUND_REQUIRED` | `REFUNDED` | Admin records manual settlement (`POST /admin/orders/:id/resolve-refund`); linked tickets -> `CANCELLED` |
| **Payment** | `INITIATING` | `PENDING`, `INITIATION_UNKNOWN`, `FAILED` | Persisted before SkyPay HTTP call; `INITIATION_UNKNOWN` on network timeout |
| **Payment** | `INITIATION_UNKNOWN` | `PENDING`, `SUCCESS`, `FAILED`, `CANCELLED` | Resolved via `POST /payments/:id/verify` or callback |
| **Payment** | `PENDING` | `SUCCESS`, `FAILED`, `CANCELLED` | Authoritative SkyPay `VerifyPayment` result |
| **Ticket** | `VALID` | `USED`, `SUSPENDED`, `CANCELLED` | `USED` on atomic entrance check-in (`event=APPROVED`); `SUSPENDED` on event suspend; `CANCELLED` on refund |
| **Ticket** | `SUSPENDED` | `VALID`, `CANCELLED` | `VALID` ONLY on event reinstate (`order=CONFIRMED`); `CANCELLED` if order refunded |
| **Ticket** | `USED` / `CANCELLED` | *(Terminal)* | Never restored or reused |

**Refund Lifecycle Distinction (`[Assumption]` / `[Open-Question]`):**
Automated gateway refunds (`SkyPay` refund APIs) and customer self-service refund requests are out of scope (`DEC-21`). Conceptually, refund handling distinguishes five non-interchangeable stages: **(1) Required** (`orders.status = 'REFUND_REQUIRED'` flagged automatically on unfulfillable `SUCCESS` payments or by Admin), **(2) Requested**, **(3) Approved**, **(4) Processed** (executed externally via SkyPay merchant portal/bank), and **(5) Confirmed** (recorded by Admin via `POST /admin/orders/:id/resolve-refund` -> `orders.status = 'REFUNDED'`, `tickets.status = 'CANCELLED'`, and `audit_logs`). Multi-step customer refund request/approval workflows (`UR-09`) remain an `[Open-Question]` requiring DAFTech business policy confirmation.

---

## 8. SYSTEM ARCHITECTURE

The platform follows a **Three-Tier Modular Monolith** (`Angular SPA -> Go REST API -> PostgreSQL`), ideal for reliability, transactional atomicity, and practical single-team student/internship delivery.

```text
+-------------------------------------------------------------------+
|                     ANGULAR FRONTEND (SPA)                        |
|   Public / Customer Portal  |  Organizer Portal  |  Admin Portal  |
|   Lazy Routes · AuthInterceptor · ErrorInterceptor · Guards       |
+---------------------------------+---------------------------------+
                                  | HTTPS / REST (JSON, PDF, XLSX)
                                  v
+-------------------------------------------------------------------+
|                      GO BACKEND (Gin + GORM)                      |
| Middleware: RequestID -> slog -> Recovery -> SecurityHeaders      |
|             -> CORS -> RateLimit -> JWTAuth -> RBAC               |
| +---------------------------------------------------------------+ |
| | Handlers (Binding, Validation, Swagger Annotations, DTOs)     | |
| +-------------------------------+-------------------------------+ |
|                                 |                                 |
| +-------------------------------v-------------------------------+ |
| | Services + TransactionManager (WithTx)                        | |
| | Auth · User · Organizer · Event · Inventory · Reservation     | |
| | Order · Payment · Ticket/QR/PDF · Commission · Report/Excel   | |
| +-------------------------------+-------------------------------+ |
|                                 |                                 |
| +-------------------------------v-------------------------------+ |
| | Repositories (GORM + Parameterized SQL + FOR UPDATE Locking)  | |
| +---------------------------------------------------------------+ |
| Workers: Reservation Expiry Sweeper (FOR UPDATE SKIP LOCKED)      |
| Integrations: SkyPay PaymentGateway | StorageService (Local/S3)   |
+----------------+--------------------------------+-----------------+
                 |                                |
                 v                                v
+--------------------------------+   +------------------------------+
|          POSTGRESQL            |   |      EXTERNAL / STORAGE      |
| 18 Tables · Triggers · Indexes |   | - SkyPay Payment Gateway     |
| ACID Transactions              |   | - Protected Local Upload Dir |
+--------------------------------+   +------------------------------+
```

---

## 9. BACKEND ARCHITECTURE (GOLANG)

### 9.1 Layer Responsibilities
- **Handlers (`internal/handlers/`):** Bind JSON/query/path/multipart data, validate DTO tags via `go-playground/validator`, read `auth.Claims` from Gin context, invoke service interfaces, and serialize standard JSON envelopes or file streams (`PDF`/`XLSX`). **No business rules or DB queries in handlers.**
- **Services (`internal/services/`):** Enforce business rules, ownership authorization checks, inventory/commission logic, PDF/Excel/QR rendering, and transaction orchestration via `TransactionManager`. **Services depend on Go repository interfaces (not concrete GORM structs)** so business logic is unit-testable with in-memory adapters without requiring a running PostgreSQL instance.
- **Repositories (`internal/repositories/`):** Concrete PostgreSQL/GORM implementations of repository interfaces. Accept `context.Context` so they seamlessly participate in an ambient transaction when invoked inside `TransactionManager.WithinTransaction(ctx, ...)`.
- **Models & DTOs (`internal/models/`, `internal/dto/`):** Database structs stay decoupled from HTTP request/response DTOs so internal fields (e.g., `password_hash`, `storage_key`, `qr_token_hash`) never leak in JSON responses.
- **Global Lock Ordering (Deadlock Prevention):** Every multi-row transaction (`TX1`, `TX2`, `TX3`, `ReservationExpirySweeper`, `EventSuspension`) acquires row locks strictly in the canonical hierarchy: `events` -> `orders` -> `payments` -> `reservations` -> `ticket_categories` (always sorted by `id ASC`).
- **Background Worker & Graceful Shutdown:** `ReservationExpirySweeper` uses `time.NewTicker` (never `time.Sleep`), respects `context.Context` cancellation, and drains via `sync.WaitGroup` alongside `http.Server.Shutdown(ctx)` on `SIGINT`/`SIGTERM`.

### 9.2 Cross-Repository Transaction Management `[Tech-Decision]`
```go
type TransactionManager interface {
    WithinTransaction(ctx context.Context, fn func(txCtx context.Context) error) error
}
```
`WithinTransaction` begins a `*gorm.DB` transaction, attaches it to `txCtx`, commits if `fn` returns `nil`, and rolls back on any error or panic. Every repository calls `database.DBFromContext(ctx, defaultDB)` so multi-repository operations (reservations, payment confirmation, suspension) run in a single ACID transaction.

### 9.3 Standard API Envelopes & Error Mapping
- **Success (Single):** `{ "data": { ... } }`
- **Success (Paginated):** `{ "data": [ ... ], "pagination": { "page": 1, "limit": 20, "total": 100, "total_pages": 5 } }`
- **Error:** `{ "error": { "code": "ERROR_CODE", "message": "Human readable summary", "details": [] }, "request_id": "..." }`
- Domain errors (`ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ErrInsufficientInventory`, `ErrInvalidStateTransition`, `ErrValidation`, `ErrSemanticRule`) map centrally in a response helper: malformed JSON / DTO syntax validation -> `400 Bad Request`; domain semantic rule violation (e.g., submitting event without legal docs/categories) -> `422 Unprocessable Entity`; unauthorized -> `401`; forbidden -> `403`; not found -> `404`; state/inventory/uniqueness conflict -> `409`.

### 9.4 Middleware Pipeline
1. `RequestID` (UUID `X-Request-ID`)
2. `RequestLogger` (`log/slog` JSON logs with method, path, status, latency, `request_id`, `user_id`)
3. `Recovery` (panic -> `500 INTERNAL_ERROR`)
4. `SecurityHeaders` (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `CSP`, `HSTS`)
5. `CORS` (explicit frontend origin + `AllowCredentials: true` for refresh cookie)
6. `RateLimiter` (token-bucket per IP/route on `/auth/*`, `/reservations`, `/payments`, `/webhooks`)
7. `JWTAuth` (validates JWT signature/algorithm `HS256`, `exp`, and performs lightweight PK lookup on `users` verifying `is_active = TRUE` and `claims.tv == users.token_version`) & `RequireRole(...)`

### 9.5 Configuration, Migrations & Logging
- **Configuration, Migrations & Server Timeouts:**
  - Typed config loaded via environment variables (`caarlos0/env` or `viper`) with fail-fast startup validation (`JWT_SECRET`, `QR_HMAC_SECRETS`, `DATABASE_URL`, `RESERVATION_TTL_MINUTES`, `DEFAULT_CURRENCY`, `COOKIE_SECURE`, `ENABLE_SWAGGER`, `SKYPAY_*`, `UPLOAD_DIR`).
  - `http.Server` configured with explicit `ReadHeaderTimeout` (5s), `ReadTimeout` (15s), `WriteTimeout` (30s), `IdleTimeout` (60s), and `http.MaxBytesReader` body limits to prevent Slowloris and memory exhaustion DoS.
  - Database schema managed exclusively by `golang-migrate` SQL files (`migrations/*.up.sql` / `.down.sql`). GORM `AutoMigrate` is disabled.

---

## 10. FRONTEND ARCHITECTURE (ANGULAR)

- **Structure:** Standalone Angular components (Angular 19+ LTS) using `inject()` DI, Signals (`signal`, `computed`) for client state, built-in control flow (`@if`, `@for`, `@switch`), and feature-based **lazy-loaded routes** (`loadChildren` / `loadComponent`) for optimal bundle loading (`[SRS §6.2]`).
- **Routing & Guards (Functional `CanActivateFn`):**
  - Public routes (`features/events`, `features/auth`): `/`, `/events`, `/events/:id`, `/auth/login`, `/auth/register`.
  - Customer routes (`/customer/*`, `authGuard` + `roleGuard(['CUSTOMER'])`): `/customer/checkout/:reservationId`, `/customer/orders`, `/customer/tickets`, `/customer/tickets/:id`, `/customer/notifications`, `/customer/profile`.
  - Organizer routes (`/organizer/*`, `authGuard` + `roleGuard(['ORGANIZER'])`, with `approvedOrganizerGuard` protecting `/organizer/events/*`, `/organizer/sales`, `/organizer/reports`, `/organizer/verify-tickets`): `/organizer/dashboard`, `/organizer/profile`, `/organizer/events`, `/organizer/events/new`, `/organizer/events/:id/edit`, `/organizer/sales`, `/organizer/reports`, `/organizer/verify-tickets`, `/organizer/notifications`.
  - Admin routes (`/admin/*`, `authGuard` + `roleGuard(['ADMIN'])`): `/admin/dashboard`, `/admin/users`, `/admin/organizers`, `/admin/events`, `/admin/commissions`, `/admin/transactions`, `/admin/reports`, `/admin/audit-logs`, `/admin/notifications`.
- **HTTP Interceptors (Functional `HttpInterceptorFn` via `provideHttpClient(withInterceptors([...]))`):**
  - `authInterceptor`: Attaches `Authorization: Bearer <accessToken>` from in-memory `AuthService` (Signals); on `401`, queues concurrent requests, calls `POST /auth/refresh` (with `withCredentials: true`), and retries or redirects to login.
  - `errorInterceptor`: Maps backend `{ error: { code, message, details } }` into consistent toast/form error states.
  - `loadingInterceptor`: Drives global/scoped loading indicators.
- **Services, UI States & Downloads:** Typed API services (`EventService`, `ReservationService`, `PaymentService`, `TicketService`, `ReportService`, etc.). Reusable `shared/` components enforce consistent **Loading**, **Error** (with retry), and **Empty** UI states across all data views. Ticket QR codes render client-side from `qr_payload` (e.g., `qrcode`) and PDF ticket / PDF & Excel report downloads use `HttpClient` with `responseType: 'blob'`.
- **Forms & Role UI:** Angular Reactive Forms mirror backend validation for fast UX; role-based navigation hides unauthorized links while relying strictly on Go backend enforcement for security.

---

## 11. TECHNOLOGY STACK

| Component | Technology | Version-Selection Criteria & Notes |
|---|---|---|
| Backend Language | **Go (Golang)** | Actively supported upstream Go release (e.g., Go 1.23+/1.24+); run `govulncheck` before Phase 2 freeze |
| HTTP Framework | **Gin** (`github.com/gin-gonic/gin`) | Latest stable v1 release compatible with selected Go toolchain |
| Data Access | **GORM** (`gorm.io/gorm`) + `pgx` PostgreSQL driver | Latest stable GORM + `pgx/v5`; explicit parameterized SQL for locking/reports |
| Migrations | **golang-migrate** (`github.com/golang-migrate/migrate/v4`) | Latest stable CLI/library; sole schema authority (`AutoMigrate` disabled) |
| Validation | **go-playground/validator/v10** | Latest stable v10 for struct & DTO validation |
| Auth & Crypto | **golang-jwt/jwt/v5**, `golang.org/x/crypto/bcrypt`, stdlib `crypto/hmac` | Latest maintained v5 / `x/crypto`; JWT `HS256`, bcrypt, QR HMAC |
| QR Code | **go-qrcode** (`github.com/skip2/go-qrcode`) | Stable PNG QR generator embedded in PDF tickets |
| PDF Generation | **maroto/v2** or **go-pdf/fpdf** | Actively maintained Go PDF library supporting PNG image embedding & tables |
| Excel Export | **excelize/v2** (`github.com/xuri/excelize/v2`) | Latest stable v2 for `.xlsx` report exports |
| API Docs | **swaggo/swag** + **gin-swagger** | Latest stable version compatible with selected Go toolchain |
| Logging | Go stdlib **log/slog** | Structured JSON logs |
| Frontend | **Angular** + **TypeScript** + **Tailwind CSS** + **Chart.js** | Actively supported Angular LTS release (v18+/v19+ supporting standalone APIs & Signals) |
| Database | **PostgreSQL** | Actively supported PostgreSQL major release (v15+ supporting `gen_random_uuid()`, partial indexes, `FOR UPDATE SKIP LOCKED`) |
| Payment Gateway | **SkyPay** | Behind `PaymentGateway` interface |
| Container / VCS | **Docker / Docker Compose** + **Git** | Local/demo deployment |

---

## 12. PROJECT STRUCTURE

```text
event-ticketing-management-system/
├── backend/
│   ├── cmd/
│   │   └── api/main.go
│   ├── internal/
│   │   ├── config/
│   │   ├── database/          # Postgres pool + TransactionManager
│   │   ├── models/            # Entity models & status constants
│   │   ├── dto/               # Request/Response structs & envelopes
│   │   ├── handlers/          # Gin handlers (Swagger annotated)
│   │   ├── services/          # Business logic, QR/PDF/Excel generation
│   │   ├── repositories/      # GORM/SQL queries & row locks
│   │   ├── middleware/        # Auth, RBAC, CORS, RateLimit, slog, Headers
│   │   ├── routes/            # /api/v1 route tree
│   │   ├── integrations/
│   │   │   ├── skypay/        # PaymentGateway interface + SkyPay/Mock clients
│   │   │   └── storage/       # StorageService interface + LocalDisk implementation
│   │   ├── jobs/              # Reservation expiry worker (SKIP LOCKED)
│   │   └── utils/             # HMAC QR signer, magic-byte validator, rounding
│   ├── migrations/            # 0001_init.up.sql / .down.sql ...
│   ├── docs/                  # swaggo generated swagger.json / swagger.yaml
│   ├── tests/                 # integration & concurrency tests
│   ├── .env.example
│   └── go.mod
├── frontend/
│   └── src/app/
│       ├── core/              # guards, interceptors, auth & notification services
│       ├── shared/            # reusable UI (loading/error/empty states, pagination, badges)
│       └── features/
│           ├── auth/
│           ├── events/        # public event discovery & detail views
│           ├── customer/
│           ├── organizer/
│           └── admin/
├── docs/                      # SRS & Phase 1 finalized documentation
├── docker-compose.yml
└── README.md
```

---

## 13. COMPLETE POSTGRESQL DATABASE DESIGN

### 13.1 Schema Overview (18 Final Tables)
Eliminated redundant `event_reviews` and `organizer_reviews` tables; multi-round review history and comments are stored durably in `audit_logs` alongside latest review fields on `organizer_profiles` and `events`.

**PostgreSQL Design Rationale:**
- **Opaque Primary Keys (`UUID`):** All entity tables use `UUID DEFAULT gen_random_uuid()` rather than sequential `BIGINT IDENTITY` to prevent horizontal ID enumeration across public/authenticated REST URLs (`/events/:id`, `/orders/:id`, `/my-tickets/:id`).
- **Timestamps & Money:** All temporal columns use `TIMESTAMPTZ` (never bare `TIMESTAMP` or `TIMETZ`); all monetary/rate columns use `NUMERIC(12,2)` / `NUMERIC(5,2)` (never `MONEY` or floating-point types). Currency codes use `TEXT` with `CHECK (currency ~ '^[A-Z]{3}$')` (avoiding fixed-width `CHAR(n)` padding).
- **Explicit Foreign Key Indexes:** Because PostgreSQL does not auto-index referencing FK columns, every FK column used in joins, deletes, or lookups has an explicit index in §13.3.

### 13.2 Table Definitions

#### 1. `users`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `full_name` | `VARCHAR(150)` | `NOT NULL` |
| `email` | `VARCHAR(255)` | `NOT NULL, CHECK (email = LOWER(email))` *(case-insensitive uniqueness enforced by `uq_users_email_lower`)* |
| `password_hash` | `TEXT` | `NOT NULL` |
| `phone` | `VARCHAR(30)` | `NULL` |
| `role` | `VARCHAR(20)` | `NOT NULL, CHECK (role IN ('ADMIN','ORGANIZER','CUSTOMER'))` |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` |
| `token_version` | `INTEGER` | `NOT NULL DEFAULT 1, CHECK (token_version > 0)` *(incremented on deactivation & password change to invalidate active JWTs immediately)* |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 2. `organizer_profiles`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `user_id` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, UNIQUE, NOT NULL` |
| `organization_name` | `VARCHAR(200)` | `NOT NULL` |
| `organization_type` | `VARCHAR(100)` | `NULL` |
| `registration_number` | `VARCHAR(100)` | `NULL` |
| `contact_email` | `VARCHAR(255)` | `NOT NULL` |
| `contact_phone` | `VARCHAR(30)` | `NOT NULL` |
| `address` | `TEXT` | `NULL` |
| `approval_status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'PENDING', CHECK (approval_status IN ('PENDING','APPROVED','REJECTED'))` |
| `rejection_reason` | `TEXT` | `NULL` |
| `reviewed_by` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NULL` |
| `reviewed_at` | `TIMESTAMPTZ` | `NULL` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 3. `organizer_documents`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `organizer_id` | `UUID` | `FK -> organizer_profiles(id) ON DELETE RESTRICT, NOT NULL` |
| `document_type` | `VARCHAR(100)` | `NOT NULL` |
| `file_name` | `VARCHAR(255)` | `NOT NULL` |
| `storage_key` | `TEXT` | `UNIQUE, NOT NULL` |
| `mime_type` | `VARCHAR(100)` | `NOT NULL` |
| `file_size` | `BIGINT` | `NOT NULL, CHECK (file_size > 0)` |
| `uploaded_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 4. `events`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `organizer_id` | `UUID` | `FK -> organizer_profiles(id) ON DELETE RESTRICT, NOT NULL` |
| `name` | `VARCHAR(200)` | `NOT NULL` |
| `category` | `VARCHAR(50)` | `NOT NULL, CHECK (category IN ('CONCERT','FESTIVAL','EXHIBITION','SPORTS','CONFERENCE','OTHER'))` |
| `description` | `TEXT` | `NOT NULL` |
| `start_date` | `TIMESTAMPTZ` | `NOT NULL` |
| `end_date` | `TIMESTAMPTZ` | `NULL, CHECK (end_date IS NULL OR end_date >= start_date)` |
| `location` | `TEXT` | `NOT NULL` |
| `capacity` | `INTEGER` | `NOT NULL, CHECK (capacity > 0)` |
| `status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'DRAFT', CHECK (status IN ('DRAFT','PENDING_REVIEW','CHANGES_REQUESTED','APPROVED','REJECTED','SUSPENDED'))` |
| `review_comments` | `TEXT` | `NULL` *(stores rejection reason or correction instructions)* |
| `reviewed_by` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NULL` |
| `reviewed_at` | `TIMESTAMPTZ` | `NULL` |
| `published_at` | `TIMESTAMPTZ` | `NULL` |
| `suspended_by` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NULL` |
| `suspended_at` | `TIMESTAMPTZ` | `NULL` |
| `suspension_reason` | `TEXT` | `NULL` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 5. `event_documents`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NOT NULL` |
| `document_type` | `VARCHAR(100)` | `NOT NULL` |
| `file_name` | `VARCHAR(255)` | `NOT NULL` |
| `storage_key` | `TEXT` | `UNIQUE, NOT NULL` |
| `mime_type` | `VARCHAR(100)` | `NOT NULL` |
| `file_size` | `BIGINT` | `NOT NULL, CHECK (file_size > 0)` |
| `uploaded_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 6. `event_images`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NOT NULL` |
| `file_name` | `VARCHAR(255)` | `NOT NULL` |
| `storage_key` | `TEXT` | `UNIQUE, NOT NULL` |
| `mime_type` | `VARCHAR(100)` | `NOT NULL` |
| `file_size` | `BIGINT` | `NOT NULL, CHECK (file_size > 0)` |
| `is_primary` | `BOOLEAN` | `NOT NULL DEFAULT FALSE` |
| `uploaded_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 7. `ticket_categories`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NOT NULL` |
| `name` | `VARCHAR(100)` | `NOT NULL` |
| `description` | `TEXT` | `NOT NULL` *(SRS Ticket Package: package benefits)* |
| `price` | `NUMERIC(12,2)` | `NOT NULL, CHECK (price >= 0)` |
| `currency` | `TEXT` | `NOT NULL, CHECK (currency ~ '^[A-Z]{3}$')` *(matches platform currency `DEFAULT_CURRENCY`)* |
| `total_quantity` | `INTEGER` | `NOT NULL, CHECK (total_quantity >= 0 AND (is_active = FALSE OR total_quantity > 0))` |
| `sold_quantity` | `INTEGER` | `NOT NULL DEFAULT 0, CHECK (sold_quantity >= 0)` |
| `reserved_quantity` | `INTEGER` | `NOT NULL DEFAULT 0, CHECK (reserved_quantity >= 0)` |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

Table-level constraints: `UNIQUE (event_id, name)`, `CHECK (sold_quantity + reserved_quantity <= total_quantity)`, plus PostgreSQL capacity trigger ensuring `SUM(total_quantity) <= events.capacity`. Physical `DELETE` is allowed only when zero `reservation_items` and `order_items` reference the category; historical categories use `is_active = FALSE` (and may lower `total_quantity` down to `sold_quantity + reserved_quantity`, including `0`).

#### 8. `reservations`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `customer_id` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NOT NULL` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NOT NULL` |
| `status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'ACTIVE', CHECK (status IN ('ACTIVE','CONFIRMED','EXPIRED','CANCELLED'))` |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 9. `reservation_items`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `reservation_id` | `UUID` | `FK -> reservations(id) ON DELETE CASCADE, NOT NULL` |
| `ticket_category_id` | `UUID` | `FK -> ticket_categories(id) ON DELETE RESTRICT, NOT NULL` |
| `quantity` | `INTEGER` | `NOT NULL, CHECK (quantity > 0)` |
| `unit_price` | `NUMERIC(12,2)` | `NOT NULL, CHECK (unit_price >= 0)` |

Constraint: `UNIQUE (reservation_id, ticket_category_id)`

#### 10. `orders`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `order_number` | `VARCHAR(50)` | `UNIQUE, NOT NULL` |
| `customer_id` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NOT NULL` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NOT NULL` |
| `reservation_id` | `UUID` | `FK -> reservations(id) ON DELETE RESTRICT, UNIQUE, NOT NULL` |
| `total_amount` | `NUMERIC(12,2)` | `NOT NULL, CHECK (total_amount >= 0)` |
| `currency` | `TEXT` | `NOT NULL, CHECK (currency ~ '^[A-Z]{3}$')` |
| `status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'PENDING', CHECK (status IN ('PENDING','CONFIRMED','FAILED','CANCELLED','EXPIRED','REFUND_REQUIRED','REFUNDED'))` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 11. `order_items`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `order_id` | `UUID` | `FK -> orders(id) ON DELETE RESTRICT, NOT NULL` |
| `ticket_category_id` | `UUID` | `FK -> ticket_categories(id) ON DELETE RESTRICT, NOT NULL` |
| `quantity` | `INTEGER` | `NOT NULL, CHECK (quantity > 0)` |
| `unit_price` | `NUMERIC(12,2)` | `NOT NULL, CHECK (unit_price >= 0)` |
| `line_total` | `NUMERIC(12,2)` | `NOT NULL, CHECK (line_total = quantity * unit_price)` |

Constraint: `UNIQUE (order_id, ticket_category_id)`

#### 12. `payments`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `order_id` | `UUID` | `FK -> orders(id) ON DELETE RESTRICT, NOT NULL` |
| `provider` | `VARCHAR(50)` | `NOT NULL DEFAULT 'SKYPAY'` |
| `payment_reference` | `VARCHAR(100)` | `UNIQUE, NOT NULL` |
| `provider_reference` | `VARCHAR(150)` | `NULL` |
| `idempotency_key` | `VARCHAR(150)` | `NOT NULL` |
| `amount` | `NUMERIC(12,2)` | `NOT NULL, CHECK (amount >= 0)` |
| `currency` | `TEXT` | `NOT NULL, CHECK (currency ~ '^[A-Z]{3}$')` |
| `status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'INITIATING', CHECK (status IN ('INITIATING','PENDING','INITIATION_UNKNOWN','SUCCESS','FAILED','CANCELLED'))` |
| `failure_reason` | `TEXT` | `NULL` |
| `raw_provider_payload` | `JSONB` | `NULL` |
| `verified_at` | `TIMESTAMPTZ` | `NULL` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

Constraint: `UNIQUE (order_id, idempotency_key)`

#### 13. `tickets`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `ticket_number` | `VARCHAR(100)` | `UNIQUE, NOT NULL` |
| `order_item_id` | `UUID` | `FK -> order_items(id) ON DELETE RESTRICT, NOT NULL` |
| `ticket_sequence` | `INTEGER` | `NOT NULL, CHECK (ticket_sequence > 0)` |
| `qr_payload` | `TEXT` | `UNIQUE, NOT NULL` *(HMAC-signed token used to render QR code)* |
| `qr_token_hash` | `TEXT` | `UNIQUE, NOT NULL` *(SHA-256 of `qr_payload` for indexed check-in)* |
| `status` | `VARCHAR(30)` | `NOT NULL DEFAULT 'VALID', CHECK (status IN ('VALID','USED','CANCELLED','SUSPENDED'))` |
| `issued_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `checked_in_at` | `TIMESTAMPTZ` | `NULL` |

Constraint: `UNIQUE (order_item_id, ticket_sequence)`

#### 14. `commission_rules`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `scope_type` | `VARCHAR(20)` | `NOT NULL, CHECK (scope_type IN ('GLOBAL','ORGANIZER','EVENT'))` |
| `organizer_id` | `UUID` | `FK -> organizer_profiles(id) ON DELETE RESTRICT, NULL` |
| `event_id` | `UUID` | `FK -> events(id) ON DELETE RESTRICT, NULL` |
| `rate` | `NUMERIC(5,2)` | `NOT NULL, CHECK (rate >= 0 AND rate <= 100)` |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` |
| `created_by` | `UUID` | `FK -> users(id) ON DELETE RESTRICT, NULL` *(NULL allowed only for initial system seed)* |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

Scope integrity check:
```sql
CHECK (
  (scope_type = 'GLOBAL'    AND organizer_id IS NULL AND event_id IS NULL) OR
  (scope_type = 'ORGANIZER' AND organizer_id IS NOT NULL AND event_id IS NULL) OR
  (scope_type = 'EVENT'     AND event_id IS NOT NULL AND organizer_id IS NULL)
)
```

#### 15. `commission_records`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `order_id` | `UUID` | `FK -> orders(id) ON DELETE RESTRICT, UNIQUE, NOT NULL` |
| `commission_rule_id` | `UUID` | `FK -> commission_rules(id) ON DELETE RESTRICT, NOT NULL` |
| `gross_amount` | `NUMERIC(12,2)` | `NOT NULL, CHECK (gross_amount >= 0)` |
| `currency` | `TEXT` | `NOT NULL, CHECK (currency ~ '^[A-Z]{3}$')` |
| `commission_rate` | `NUMERIC(5,2)` | `NOT NULL, CHECK (commission_rate >= 0 AND commission_rate <= 100)` |
| `commission_amount` | `NUMERIC(12,2)` | `NOT NULL, CHECK (commission_amount >= 0)` |
| `organizer_net_amount` | `NUMERIC(12,2)` | `NOT NULL, CHECK (organizer_net_amount >= 0)` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

Constraint: `CHECK (commission_amount + organizer_net_amount = gross_amount)`

#### 16. `notifications`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `user_id` | `UUID` | `FK -> users(id) ON DELETE CASCADE, NOT NULL` |
| `title` | `VARCHAR(200)` | `NOT NULL` |
| `message` | `TEXT` | `NOT NULL` |
| `type` | `VARCHAR(50)` | `NOT NULL` |
| `is_read` | `BOOLEAN` | `NOT NULL DEFAULT FALSE` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 17. `audit_logs`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `user_id` | `UUID` | `FK -> users(id) ON DELETE SET NULL, NULL` |
| `action` | `VARCHAR(100)` | `NOT NULL` |
| `entity_type` | `VARCHAR(100)` | `NOT NULL` |
| `entity_id` | `UUID` | `NULL` |
| `details` | `JSONB` | `NULL` |
| `ip_address` | `INET` | `NULL` |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

#### 18. `refresh_tokens`
| Column | Type | Constraints |
|---|---|---|
| `id` | `UUID` | `PK DEFAULT gen_random_uuid()` |
| `user_id` | `UUID` | `FK -> users(id) ON DELETE CASCADE, NOT NULL` |
| `family_id` | `UUID` | `NOT NULL` *(identifies the login session family for reuse revocation)* |
| `parent_token_id` | `UUID` | `FK -> refresh_tokens(id) ON DELETE SET NULL, NULL` |
| `token_hash` | `TEXT` | `UNIQUE, NOT NULL` *(SHA-256 of raw 32-byte `crypto/rand` token; raw token never stored)* |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL` |
| `used_at` | `TIMESTAMPTZ` | `NULL` *(set when rotated)* |
| `revoked_at` | `TIMESTAMPTZ` | `NULL` |
| `revoke_reason` | `VARCHAR(50)` | `NULL` *(`ROTATED`, `LOGOUT`, `REUSE_DETECTED`, `USER_DEACTIVATED`, `PASSWORD_CHANGED`)* |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` |

### 13.3 Partial Unique Indexes, Performance Indexes & Triggers
- **Partial Unique Indexes:**
  - `uq_users_email_lower`: `UNIQUE (LOWER(email))`
  - `uq_event_images_primary`: `UNIQUE (event_id) WHERE is_primary = TRUE`
  - `uq_payments_provider_ref`: `UNIQUE (provider, provider_reference) WHERE provider_reference IS NOT NULL`
  - `uq_payments_one_pending_per_order`: `UNIQUE (order_id) WHERE status IN ('INITIATING','PENDING','INITIATION_UNKNOWN')` *(prevents concurrent duplicate SkyPay checkout sessions per order)*
  - `uq_payments_one_success_per_order`: `UNIQUE (order_id) WHERE status = 'SUCCESS'`
  - `uq_active_global_commission`: `UNIQUE (scope_type) WHERE scope_type = 'GLOBAL' AND is_active = TRUE`
  - `uq_active_organizer_commission`: `UNIQUE (organizer_id) WHERE scope_type = 'ORGANIZER' AND is_active = TRUE`
  - `uq_active_event_commission`: `UNIQUE (event_id) WHERE scope_type = 'EVENT' AND is_active = TRUE`
- **Query & Foreign-Key Indexes:**
  - `users (role, is_active)`
  - `organizer_profiles (approval_status)`
  - `organizer_documents (organizer_id)`
  - `events (status, start_date)`, `events (category, start_date)`, `events (organizer_id, status)` *(optional `pg_trgm` GIN index on `name` and `location` if substring search scales)*
  - `event_documents (event_id)`
  - `event_images (event_id)`
  - `ticket_categories (event_id, is_active)`
  - `reservations (expires_at) WHERE status = 'ACTIVE'`, `reservations (customer_id, status)`, `reservations (event_id, status)`
  - `reservation_items (ticket_category_id)`
  - `orders (customer_id, created_at DESC)`, `orders (event_id, status)`, `orders (status, created_at DESC)`
  - `order_items (ticket_category_id)`
  - `payments (order_id, created_at DESC)`, `payments (status, created_at DESC)`
  - `tickets (order_item_id, status)` *(note: `ticket_number`, `qr_payload`, and `qr_token_hash` already have unique B-tree indexes)*
  - `commission_rules (organizer_id)`, `commission_rules (event_id)`
  - `commission_records (commission_rule_id)`, `commission_records (created_at)`
  - `notifications (user_id, is_read, created_at DESC)`
  - `audit_logs (entity_type, entity_id, created_at DESC)`, `audit_logs (user_id, created_at DESC)`
  - `refresh_tokens (user_id)`, `refresh_tokens (family_id)`, `refresh_tokens (expires_at)`
- **Database Triggers, Concurrency Locking & Audit Protection:**
  1. **Concurrency-Safe Event Capacity Enforcement (`READ COMMITTED` + Canonical Lock Order):**
     Under PostgreSQL `REPEATABLE READ`, a bare `SELECT ... FOR UPDATE` on `events` without modifying `events` does **not** trigger a serialization failure when another transaction inserts into `ticket_categories`, so a transaction-level snapshot could miss concurrent inserts. Furthermore, an `AFTER` trigger on `ticket_categories` that acquires `events FOR UPDATE` *after* updating `ticket_categories` would invert the global lock order and risk deadlocks (`40P01`) against `UPDATE events SET capacity`. Therefore:
     - All Go service write paths (`CreateCategory`, `UpdateCategory`, `DeleteCategory`, `UpdateEventCapacity`) **must** execute under `READ COMMITTED` and lock the parent `events` row **first** (`SELECT capacity FROM events WHERE id = $1 FOR UPDATE`) before touching `ticket_categories`.
     - As a defense-in-depth DB invariant, `enforce_event_capacity()` validates `SUM(total_quantity) <= capacity` under `FOR UPDATE`:
       ```sql
       CREATE OR REPLACE FUNCTION enforce_event_capacity() RETURNS TRIGGER AS $$
       DECLARE
           v_event_id UUID := COALESCE(NEW.event_id, OLD.event_id);
           v_capacity INTEGER;
           v_allocated INTEGER;
       BEGIN
           SELECT capacity INTO v_capacity FROM events WHERE id = v_event_id FOR UPDATE;
           SELECT COALESCE(SUM(total_quantity), 0) INTO v_allocated
           FROM ticket_categories WHERE event_id = v_event_id;
           IF v_allocated > v_capacity THEN
               RAISE EXCEPTION 'allocated ticket quantity (%) exceeds event capacity (%)', v_allocated, v_capacity
                   USING ERRCODE = 'check_violation';
           END IF;
           RETURN NULL;
       END;
       $$ LANGUAGE plpgsql;
       ```
       *(Attached as `AFTER INSERT OR UPDATE OF total_quantity, event_id` on `ticket_categories` and `AFTER UPDATE OF capacity` on `events`.)*
  2. **Append-Only Audit Log Protection:** Application DB role (`daftech_app`) is granted `SELECT, INSERT` only on `audit_logs` (`REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM daftech_app`), reinforced by a `BEFORE UPDATE OR DELETE ON audit_logs` trigger raising an exception (`audit_logs is append-only`). *(Honest limitation: database superusers/DBAs retain infrastructure-level override privileges.)*
  3. **`set_updated_at` Trigger:** Automatically maintains `updated_at = NOW()` on mutable tables (`users`, `organizer_profiles`, `events`, `ticket_categories`, `reservations`, `orders`, `payments`, `commission_rules`).

---

## 14. ENTITY RELATIONSHIP DIAGRAM & RELATIONSHIPS

```mermaid
erDiagram
    USERS ||--o| ORGANIZER_PROFILES : owns
    USERS ||--o{ RESERVATIONS : creates
    USERS ||--o{ ORDERS : places
    USERS ||--o{ NOTIFICATIONS : receives
    USERS ||--o{ AUDIT_LOGS : triggers
    USERS ||--o{ REFRESH_TOKENS : holds

    ORGANIZER_PROFILES ||--o{ ORGANIZER_DOCUMENTS : uploads
    ORGANIZER_PROFILES ||--o{ EVENTS : manages
    ORGANIZER_PROFILES ||--o{ COMMISSION_RULES : scoped_to

    EVENTS ||--o{ EVENT_DOCUMENTS : attaches
    EVENTS ||--o{ EVENT_IMAGES : displays
    EVENTS ||--o{ TICKET_CATEGORIES : defines
    EVENTS ||--o{ RESERVATIONS : targets
    EVENTS ||--o{ ORDERS : receives
    EVENTS ||--o{ COMMISSION_RULES : scoped_to

    RESERVATIONS ||--|{ RESERVATION_ITEMS : contains
    TICKET_CATEGORIES ||--o{ RESERVATION_ITEMS : holds
    RESERVATIONS ||--o| ORDERS : converts_to

    ORDERS ||--|{ ORDER_ITEMS : includes
    TICKET_CATEGORIES ||--o{ ORDER_ITEMS : sold_in
    ORDERS ||--o{ PAYMENTS : attempts
    ORDERS ||--o| COMMISSION_RECORDS : records
    COMMISSION_RULES ||--o{ COMMISSION_RECORDS : applied_by

    ORDER_ITEMS ||--o{ TICKETS : issues
```

**Key Relationship Notes:**
- `users -> organizer_profiles` (`1:0..1`): Only `ORGANIZER` users have an organizer profile.
- `reservations -> orders` (`1:0..1`): Every order originates from a single valid reservation (`orders.reservation_id UNIQUE`).
- `orders -> payments` (`1:N` with partial unique `SUCCESS` index): Tracks payment attempt history while guaranteeing at most one `SUCCESS` payment per order.
- `order_items -> tickets` (`1:N`): Generates `1..quantity` tickets indexed by `(order_item_id, ticket_sequence)`.
- `orders -> commission_records` (`1:0..1`): Created exclusively upon verified payment confirmation.

---

## 15. REST API SPECIFICATION

Base URL: `/api/v1` · Swagger UI: `/swagger/index.html` · Content-Type: `application/json` (except `multipart/form-data` uploads and `PDF`/`XLSX` binary responses).

### 15.1 Authentication & User Management
| Method | URL | Purpose | Auth / Role | Request | Success | Errors |
|---|---|---|---|---|---|---|
| `POST` | `/auth/register` | Register Customer or Organizer | Public | `{full_name, email, password, phone?, role}` | `201 {data: user}` | `400, 409` |
| `POST` | `/auth/login` | Authenticate & issue JWT + refresh cookie | Public | `{email, password}` | `200 {data: {access_token, user}}` | `401, 403, 429` |
| `POST` | `/auth/refresh` | Rotate refresh cookie & return new JWT | Refresh Cookie | Cookie `refresh_token` | `200 {data: {access_token}}` | `401, 403` |
| `POST` | `/auth/logout` | Revoke refresh token & clear cookie | JWT / Cookie | — | `204 No Content` | `401` |
| `GET` | `/auth/me` | Get authenticated user profile | JWT (Any) | — | `200 {data: user}` | `401` |
| `PATCH` | `/auth/me` | Update own profile (`full_name`, `phone`) or password | JWT (Any) | `{full_name?, phone?, current_password?, new_password?}` | `200 {data: user}` | `400, 401` |
| `GET` | `/admin/users` | List/filter all users | JWT (`ADMIN`) | `?role=&is_active=&q=&page=&limit=` | `200 Paginated Users` | `401, 403` |
| `PATCH` | `/admin/users/:id/status` | Activate/deactivate user | JWT (`ADMIN`) | `{is_active}` | `200 {data: user}` | `400, 403, 404` |

### 15.2 Organizer Management
| Method | URL | Purpose | Auth / Role | Request | Success | Errors |
|---|---|---|---|---|---|---|
| `POST` | `/organizers` | Create organizer profile | JWT (`ORGANIZER`) | `{organization_name, organization_type?, registration_number?, contact_email, contact_phone, address?}` | `201 {data: profile}` | `400, 403, 409` |
| `GET` | `/organizers/me` | Get own organizer profile & docs | JWT (`ORGANIZER`) | — | `200 {data: profile}` | `403, 404` |
| `PUT` | `/organizers/me` | Update profile / resubmit if `REJECTED` | JWT (`ORGANIZER`) | Profile fields | `200 {data: profile}` | `400, 403, 404` |
| `POST` | `/organizers/me/documents` | Upload organizer legal document | JWT (`ORGANIZER`) | `multipart: file, document_type` | `201 {data: doc}` | `400, 413, 415` |
| `GET` | `/organizers/me/documents/:docId` | Download own organizer doc | JWT (`ORGANIZER`) | — | `200 Binary Stream` | `403, 404` |
| `DELETE` | `/organizers/me/documents/:docId` | Delete own doc (`PENDING`/`REJECTED` only) | JWT (`ORGANIZER`) | — | `204 No Content` | `403, 404, 409` |
| `GET` | `/admin/organizers` | List/filter organizer applications | JWT (`ADMIN`) | `?status=&q=&page=&limit=` | `200 Paginated Organizers` | `401, 403` |
| `GET` | `/admin/organizers/:id` | Get organizer details & documents | JWT (`ADMIN`) | — | `200 {data: organizer}` | `403, 404` |
| `GET` | `/admin/organizers/:id/documents/:docId` | Download organizer legal doc | JWT (`ADMIN`) | — | `200 Binary Stream` | `403, 404` |
| `PATCH` | `/admin/organizers/:id/approve` | Approve organizer | JWT (`ADMIN`) | `{comments?}` | `200 {data: profile}` | `403, 404, 409` |
| `PATCH` | `/admin/organizers/:id/reject` | Reject organizer | JWT (`ADMIN`) | `{reason}` | `200 {data: profile}` | `400, 403, 404, 409` |

### 15.3 Events, Media & Ticket Categories
| Method | URL | Purpose | Auth / Role | Request | Success | Errors |
|---|---|---|---|---|---|---|
| `GET` | `/events` | Browse/search/filter `APPROVED` events | Public | `?q=&category=&date_from=&date_to=&location=&page=&limit=` | `200 Paginated Events` | `400` |
| `GET` | `/events/:id` | Public event details & images | Public | — | `200 {data: event}` | `404` |
| `GET` | `/events/:id/images/:imgId` | Serve event promotional image | Public | — | `200 Image Stream` | `404` |
| `GET` | `/events/:id/ticket-categories` | List active categories + `available_quantity` | Public | — | `200 {data: categories}` | `404` |
| `GET` | `/organizer/events` | List own events (all statuses) | JWT (`ORGANIZER`*) | `?status=&page=&limit=` | `200 Paginated Events` | `403` |
| `GET` | `/organizer/events/:id` | Get own event details, docs, images & categories | JWT (`ORGANIZER`*) | — | `200 {data: event}` | `403, 404` |
| `POST` | `/events` | Create `DRAFT` event | JWT (`ORGANIZER`*) | `{name, category, description, start_date, end_date?, location, capacity}` | `201 {data: event}` | `400, 403` |
| `PATCH` | `/events/:id` | Update own event (per edit rules) | JWT (`ORGANIZER`*) | Updatable event fields | `200 {data: event}` | `400, 403, 404, 409` |
| `POST` | `/events/:id/documents` | Upload event legal permit | JWT (`ORGANIZER`*) | `multipart: file, document_type` | `201 {data: doc}` | `400, 403, 413, 415` |
| `GET` | `/events/:id/documents/:docId` | Download private event legal doc | JWT (`ORG` owner/`ADMIN`) | — | `200 Binary Stream` | `403, 404` |
| `DELETE` | `/events/:id/documents/:docId` | Delete event legal doc (`DRAFT`/`CHANGES_REQUESTED`) | JWT (`ORGANIZER`*) | — | `204 No Content` | `403, 404, 409` |
| `POST` | `/events/:id/images` | Upload promotional image | JWT (`ORGANIZER`*) | `multipart: file, is_primary` | `201 {data: image}` | `400, 403, 409, 415` |
| `PATCH` | `/events/:id/images/:imgId/primary` | Set primary promotional image | JWT (`ORGANIZER`*) | — | `200 {data: image}` | `403, 404` |
| `DELETE` | `/events/:id/images/:imgId` | Delete promotional image | JWT (`ORGANIZER`*) | — | `204 No Content` | `403, 404` |
| `POST` | `/events/:id/ticket-categories` | Add ticket category | JWT (`ORGANIZER`*) | `{name, description, price, total_quantity}` | `201 {data: category}` | `400, 403, 409` |
| `PATCH` | `/events/:id/ticket-categories/:catId` | Update category/quantity/status | JWT (`ORGANIZER`*) | `{name?, description?, price?, total_quantity?, is_active?}` | `200 {data: category}` | `400, 403, 409` |
| `DELETE` | `/events/:id/ticket-categories/:catId` | Hard-delete category ONLY if zero historical refs | JWT (`ORGANIZER`*) | — | `204 No Content` | `403, 404, 409` |
| `POST` | `/events/:id/submit` | Submit event for admin review | JWT (`ORGANIZER`*) | — | `200 {data: event}` | `403, 409, 422` |
| `GET` | `/admin/events` | List/filter all events | JWT (`ADMIN`) | `?status=&organizer_id=&category=&page=&limit=` | `200 Paginated Events` | `403` |
| `GET` | `/admin/events/:id` | Get any event details, docs & categories | JWT (`ADMIN`) | — | `200 {data: event}` | `403, 404` |
| `PATCH` | `/admin/events/:id/approve` | Approve event (publishes live) | JWT (`ADMIN`) | `{comments?}` | `200 {data: event}` | `403, 404, 409` |
| `PATCH` | `/admin/events/:id/reject` | Reject event | JWT (`ADMIN`) | `{reason}` | `200 {data: event}` | `400, 403, 409` |
| `PATCH` | `/admin/events/:id/request-changes` | Request event corrections | JWT (`ADMIN`) | `{comments}` | `200 {data: event}` | `400, 403, 409` |
| `PATCH` | `/admin/events/:id/suspend` | Suspend approved event | JWT (`ADMIN`) | `{reason}` | `200 {data: event}` | `400, 403, 409` |
| `PATCH` | `/admin/events/:id/unsuspend` | Reinstate suspended event (`APPROVED`) | JWT (`ADMIN`) | `{comments?}` | `200 {data: event}` | `400, 403, 409` |

*(`ORGANIZER`* = must have `organizer_profiles.approval_status = 'APPROVED'`.)*

### 15.4 Reservations, Orders, Payments & Tickets
| Method | URL | Purpose | Auth / Role | Request | Success | Errors |
|---|---|---|---|---|---|---|
| `POST` | `/reservations` | Reserve tickets atomically | JWT (`CUSTOMER`) | `{event_id, items: [{ticket_category_id, quantity}]}` | `201 {data: reservation}` | `400, 409, 429` |
| `GET` | `/reservations/:id` | Get own reservation & expiry | JWT (`CUSTOMER`) | — | `200 {data: reservation}` | `403, 404` |
| `DELETE` | `/reservations/:id` | Cancel active reservation & release stock | JWT (`CUSTOMER`) | — | `204 No Content` | `403, 404, 409` |
| `POST` | `/reservations/:id/checkout` | Create `PENDING` order from reservation | JWT (`CUSTOMER`) | — | `201 {data: order}` | `403, 404, 409` |
| `GET` | `/orders` | List customer's orders | JWT (`CUSTOMER`) | `?status=&page=&limit=` | `200 Paginated Orders` | `403` |
| `GET` | `/orders/:id` | Get own order details & payment history | JWT (`CUSTOMER`) | — | `200 {data: order}` | `403, 404` |
| `POST` | `/payments` | Initiate SkyPay payment attempt | JWT (`CUSTOMER`) | `{order_id, idempotency_key}` | `201 {data: {payment, checkout_url}}` | `400, 403, 409, 502, 504` |
| `GET` | `/payments/:id` | Read-only payment status retrieval | JWT (`CUSTOMER` owner/`ADMIN`) | — | `200 {data: payment}` | `403, 404` |
| `POST` | `/payments/:id/verify` | Trigger server-side SkyPay verify & reconcile | JWT (`CUSTOMER` owner/`ADMIN`) | — | `200 {data: {payment, order}}` | `403, 404, 409, 502` |
| `POST` | `/payments/skypay/callback` | SkyPay async payment webhook | SkyPay Signature | Provider payload *(UR-01)* | `200 {status: "ok"}` | `400, 401, 500` |
| `GET` | `/admin/orders` | List/filter orders (incl. `REFUND_REQUIRED`) | JWT (`ADMIN`) | `?status=&event_id=&page=&limit=` | `200 Paginated Orders` | `403` |
| `POST` | `/admin/orders/:id/resolve-refund` | Record manual refund completion | JWT (`ADMIN`) | `{resolution_notes, external_refund_ref?}` | `200 {data: order}` | `400, 403, 404, 409` |
| `GET` | `/my-tickets` | List customer's purchased tickets | JWT (`CUSTOMER`) | `?event_id=&page=&limit=` | `200 Paginated Tickets` | `403` |
| `GET` | `/my-tickets/:id` | Get single ticket detail & `qr_payload` | JWT (`CUSTOMER`) | — | `200 {data: ticket}` | `403, 404` |
| `GET` | `/my-tickets/:id/download` | Download PDF electronic ticket with QR | JWT (`CUSTOMER`) | — | `200 application/pdf` | `403, 404` |
| `POST` | `/organizer/events/:id/tickets/verify` | Verify & check in ticket at entrance | JWT (`ORG`*/`ADMIN`) | `{qr_payload? , ticket_number?}` | `200 {data: ticket}` | `400, 403, 404, 409` |

### 15.5 Commissions, Dashboards, Reports, Notifications & Audit
| Method | URL | Purpose | Auth / Role | Request | Success | Errors |
|---|---|---|---|---|---|---|
| `GET` | `/admin/commission-rules` | List commission rules | JWT (`ADMIN`) | `?scope_type=&is_active=&page=&limit=` | `200 Paginated Rules` | `403` |
| `POST` | `/admin/commission-rules` | Create/replace active rule | JWT (`ADMIN`) | `{scope_type, organizer_id?, event_id?, rate}` | `201 {data: rule}` | `400, 403, 409` |
| `PATCH` | `/admin/commission-rules/:id` | Update/deactivate non-last global rule | JWT (`ADMIN`) | `{rate?, is_active?}` | `200 {data: rule}` | `400, 403, 409` |
| `GET` | `/organizer/dashboard` | Organizer KPIs & category summaries | JWT (`ORGANIZER`*) | `?from=&to=` | `200 {data: dashboard}` | `403` |
| `GET` | `/admin/dashboard` | System-wide admin KPIs & summaries | JWT (`ADMIN`) | `?from=&to=` | `200 {data: dashboard}` | `403` |
| `GET` | `/organizer/reports/:reportType` | Run/export own scoped SRS report | JWT (`ORGANIZER`*) | `?from=&to=&event_id=&format=json\|pdf\|xlsx&page=&limit=` | `200 JSON / PDF / XLSX` | `400, 403` |
| `GET` | `/admin/reports/:reportType` | Run/export all 8 SRS reports | JWT (`ADMIN`) | `?from=&to=&organizer_id=&event_id=&format=json\|pdf\|xlsx&page=&limit=` | `200 JSON / PDF / XLSX` | `400, 403` |
| `GET` | `/notifications` | List own notifications + unread count | JWT (Any) | `?is_read=&page=&limit=` | `200 Paginated Notifications` | `401` |
| `PATCH` | `/notifications/:id/read` | Mark notification read | JWT (Any) | — | `200 {data: notification}` | `403, 404` |
| `GET` | `/admin/audit-logs` | Query system audit trail | JWT (`ADMIN`) | `?entity_type=&action=&user_id=&from=&to=&page=&limit=` | `200 Paginated AuditLogs` | `403` |

*(Valid `:reportType`: `organizers` [Admin only], `events`, `ticket-sales`, `transactions`, `revenue`, `commissions`, `ticket-availability`, `event-performance`. Every monetary field across APIs and reports explicitly includes `currency`.)*

### 15.6 Key API Request / Response Examples
```json
// POST /api/v1/reservations (201 Created)
// Request:  { "event_id": "9a1f...", "items": [{ "ticket_category_id": "3c4b...", "quantity": 2 }] }
// Response:
{
  "data": {
    "id": "d21a...",
    "event_id": "9a1f...",
    "status": "ACTIVE",
    "currency": "ETB",
    "total_amount": "1500.00",
    "expires_at": "2026-12-03T16:10:00Z",
    "items": [{ "ticket_category_id": "3c4b...", "quantity": 2, "unit_price": "750.00" }]
  }
}

// POST /api/v1/payments/:id/verify (200 OK — post-suspension late SUCCESS -> REFUND_REQUIRED)
{
  "data": {
    "payment": { "id": "p81...", "payment_reference": "PAY-2026-9F2A", "amount": "1500.00", "currency": "ETB", "status": "SUCCESS" },
    "order": { "id": "o44...", "order_number": "ORD-2026-00412", "status": "REFUND_REQUIRED" }
  }
}

// Error Envelope (409 Conflict — e.g., duplicate check-in or insufficient inventory)
{
  "error": {
    "code": "INSUFFICIENT_INVENTORY",
    "message": "Requested quantity exceeds available tickets for category VIP",
    "details": []
  },
  "request_id": "req-7c1e9b0a"
}
```

---

## 16. SECURITY DESIGN

- **Passwords & Secrets:** `bcrypt` (cost >= 12, input validated 8–72 bytes); all secrets (`JWT_SECRET`, `QR_HMAC_SECRETS`, `SKYPAY_SECRET`, DB credentials) injected via environment variables, never committed to Git, logged, or sent to Angular.
- **Token Lifecycle, Session Families & Immediate Deactivation:**
  - Short-lived JWT access token (`15m`, containing `sub`, `role`, `tv` = `token_version`) held in Angular memory (never `localStorage`). `JWTAuth` validates `jwt.WithValidMethods([]string{"HS256"})`, `exp`, and performs a lightweight PK check on `users` (`is_active = TRUE` AND `token_version == claims.tv`), guaranteeing zero grace-window access after user deactivation or password change.
  - 32-byte `crypto/rand` refresh token (`7d`) stored solely as `SHA-256` (`token_hash`, raw token never persisted) in `refresh_tokens` with session `family_id` and `parent_token_id`, transported in an `HttpOnly; Secure; SameSite=Lax` cookie (`COOKIE_SECURE` configurable for local dev) scoped to `/api/v1/auth` with `Origin`/`Referer` allowlist verification.
  - **Reuse Detection:** On `POST /auth/refresh`, if a previously rotated (`used_at IS NOT NULL` / `revoke_reason = 'ROTATED'`) token is replayed, the backend revokes the entire `family_id`, logs `REFRESH_TOKEN_REUSE_DETECTED`, clears the cookie, and returns `401`. Angular's `authInterceptor` serializes concurrent `401` refreshes into a single in-flight request to avoid false-positive family revocation across concurrent API calls.
- **Authorization & Isolation:** Middleware checks JWT + role; services verify ownership (`organizer_id` / `customer_id`) on every read/write, including private legal document downloads.
- **Input, Upload & Download Security:** `go-playground/validator` on all DTOs; `http.MaxBytesReader` body size caps + `http.Server` timeouts; parameterized SQL only; magic-byte verification (`http.DetectContentType` / PDF `%PDF-` header check) + max size caps (`10 MB` docs, `5 MB` images) + UUID storage keys outside webroot (`filepath.IsLocal`/safe path join); private legal document downloads stream with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Web, Audit & Logging Security:** Production HTTPS with HSTS; strict CORS allowlist; `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, CSP headers; per-IP/route rate limiting on login, registration, reservation, payment, and webhook routes; `audit_logs` protected by `daftech_app` `INSERT`/`SELECT`-only grants + `BEFORE UPDATE OR DELETE` trigger; `slog` and `audit_logs.details` exclude passwords, tokens, `qr_payload`, and secrets; generic client error messages without stack traces or SQL details.
- **Payment & QR Integrity:** Server-side SkyPay verification; constant-time webhook signature verification (`hmac.Equal`); amount/currency matching; idempotency keys + partial unique indexes (`uq_payments_one_pending_per_order`, `uq_payments_one_success_per_order`, `uq_payments_provider_ref`).
  - **HMAC vs. Encryption & Digital Signatures:** `HMAC-SHA256` is a symmetric message authentication code providing **integrity and authenticity** using server-only secret keys (`QR_HMAC_SECRETS`), **not** encryption (confidentiality) or asymmetric PKI digital signatures. Consequently, `qr_payload` (`v1.<ticket_number>.<hmac>`) embeds only non-sensitive identifiers (`ticket_number` generated via `crypto/rand`), includes a key-version prefix (`v1`) so secrets can rotate without invalidating issued `VALID` tickets, never exposes signing secrets to Angular, and is verified server-side via `hmac.Equal` alongside `events.status == 'APPROVED'`, event ownership, and atomic `WHERE status = 'VALID'` update.

---

## 17. TESTING STRATEGY

1. **Go Unit Tests (`testing` + `testify`, Table-Driven):** Table-driven tests with `t.Run` subtests and `t.Parallel()` using in-memory repository adapters (no DB required) for commission precedence & rounding math, versioned HMAC QR signing/rotation/verification, state machine transitions (organizer/event/order/reservation/payment/ticket), magic-byte validation, and DTO validation.
2. **PostgreSQL Database & Repository Tests (Testcontainers / dedicated test Postgres):**
   - Verify all `golang-migrate` up/down migrations, `CHECK` constraints, partial unique indexes (`uq_payments_one_pending_per_order`, `uq_payments_one_success_per_order`, `uq_payments_provider_ref`), and `audit_logs` `BEFORE UPDATE OR DELETE` trigger rejection.
   - **Real PostgreSQL Transaction Concurrency Tests for `enforce_event_capacity`:** Using two concurrent Postgres connections (`READ COMMITTED` + Go barrier channels), test: (a) concurrent `CreateCategory` calls exceeding `events.capacity`; (b) concurrent `UpdateCategory` increases across two categories; and (c) `UpdateEventCapacity` reduction racing with `CreateCategory` — asserting zero deadlocks (`40P01`) and `SUM(total_quantity) <= events.capacity` after commit.
3. **Concurrency, Race & Idempotency Tests (`go test -race ./...`, Mandatory Gate):**
   - Launch 50+ concurrent goroutines calling `ReservationService.Create` against an event with 10 tickets; assert exactly 10 succeed, 40 fail cleanly, and `sold + reserved <= total_quantity`.
   - Simulate 10 concurrent duplicate SkyPay webhook calls for one order; assert exactly 1 `SUCCESS` payment, 1 `commission_records` row, and exact `N` `tickets`.
   - Simulate expiration sweeper racing with late payment confirmation, AND `SUCCESS` payment arriving after `events.status = 'SUSPENDED'` (asserting `orders.status = 'REFUND_REQUIRED'`, zero `VALID` tickets issued, and zero negative `reserved_quantity`).
4. **Go Integration & API Tests (`httptest`):** Full HTTP/auth tests (`401`/`403` cross-organizer & customer isolation, refresh token rotation + reuse-detection family revocation, immediate JWT rejection upon user deactivation), full payment lifecycle (`INITIATING`, `PENDING`, `INITIATION_UNKNOWN` reconciliation via `POST /payments/:id/verify`, `SUCCESS`, `FAILED`, `CANCELLED`) with `MockSkyPayGateway`, ticket reinstatement filtering (`SUSPENDED -> VALID` only for `CONFIRMED` non-refunded orders), and valid binary headers for PDF ticket download and PDF/Excel report exports.
5. **Angular Tests (`Vitest` / `Jasmine` + `TestBed`):** Unit and integration tests using `HttpTestingController` for `AuthInterceptor` single-flight refresh queuing, `RouterTestingHarness` for route guards (`authGuard`, `roleGuard`, `approvedOrganizerGuard`), Reactive Form validations, Loading/Error/Empty states, and blob download triggers.
6. **End-to-End & Regression Testing (`Playwright` / `Cypress`):** Deterministic E2E suite using `data-testid` and ARIA role selectors (no brittle CSS selectors or fixed `sleep` timeouts) covering Organizer registration -> Admin approval -> Event creation -> Admin approval -> Customer reservation & mock/sandbox SkyPay payment -> Ticket PDF download -> Entrance check-in -> Commission & 8 SRS reports export. Full backend (`go test -race ./...`), frontend, and DB test suites run as a mandatory regression gate before each phase sign-off.

---

## 18. EXTERNAL INTEGRATION DESIGN

### 18.1 SkyPay Payment Gateway (`internal/integrations/skypay/`) `[External-Dep]`
The backend isolates SkyPay behind a Go interface separating initiation, webhook verification, and authoritative status verification:
```go
type PaymentGateway interface {
    InitiatePayment(ctx context.Context, req InitiateRequest) (*InitiateResponse, error) // req includes PaymentReference, Amount, Currency
    VerifyPayment(ctx context.Context, paymentReference string) (*VerifyResponse, error)
    VerifyWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error)
}
```
- **Local / Test Mode:** `MockSkyPayGateway` simulates initiation (including timeout -> `INITIATION_UNKNOWN`), signed callback payloads, and `SUCCESS`/`FAILED`/`CANCELLED`/`PENDING` verification responses.
- **Exact External Information Required Before Live Integration (`[External-Dep]` / `[Open-Question]` `UR-01`):**
  1. Official SkyPay sandbox and production base URLs.
  2. API authentication mechanism and merchant credentials (API key/secret/bearer).
  3. Exact payment initiation endpoint, request JSON fields (including currency & merchant reference/idempotency support), and checkout URL response format.
  4. Callback/webhook payload schema, HTTP signature header name, and HMAC/RSA verification algorithm.
  5. Server-to-server transaction verification endpoint (including whether lookup by merchant `payment_reference` is supported when `provider_reference` was lost on timeout) and official status code mappings.

### 18.2 File Storage (`internal/integrations/storage/`) `[Tech-Decision]`
Abstracted behind `StorageService` (`Save`, `Open`, `Delete`). Phase 2 uses a local persistent directory (`UPLOAD_DIR`) mounted outside any public static folder, ensuring private legal permits can only be streamed through authenticated Go endpoints.

**Storage–Database Consistency & Compensation Protocol:**
- **Uploads:** Validate file type (magic bytes + extension), size cap, and ownership/state *first*; write file to `StorageService` with a new UUID `storage_key`; then execute the PostgreSQL `INSERT`. If the DB transaction fails or rolls back, immediately invoke compensating `StorageService.Delete(storage_key)` (logged on failure). Never insert DB metadata before `StorageService.Save` succeeds.
- **Deletions / Replacements:** Commit the PostgreSQL `DELETE` (or metadata swap) *first* inside a transaction; only **after** commit succeeds, invoke `StorageService.Delete(old_storage_key)` so DB rollback never leaves metadata pointing to a deleted file.
- **Orphaned Files:** Uncleaned files from process crashes or failed post-commit deletes are swept by an administrative/scheduled orphan-reconciliation routine comparing `UPLOAD_DIR` keys older than 24 hours against `organizer_documents`, `event_documents`, and `event_images`.

---

## 19. IMPORTANT TECHNICAL DECISIONS, ASSUMPTIONS & OPEN QUESTIONS

*(Detailed rationale for all decisions is recorded in [phase-1-final-decisions.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-final-decisions.md) and [PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md](file:///home/blart/Documents/Daftech/docs/phase1/PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md).)*

- **Technical Decisions (`[Tech-Decision]`):** Go + Gin + GORM + `golang-migrate` + `TransactionManager`; repository interfaces for unit testability; canonical lock hierarchy (`events -> orders -> payments -> reservations -> ticket_categories ASC UUID`); single `events.status` column; 18-table schema with `users.token_version`, `refresh_tokens.family_id` reuse detection, `audit_logs` DB append-only trigger + restricted app role, `payments` `INITIATING`/`INITIATION_UNKNOWN` states, `POST /payments/:id/verify` + `GET /payments/:id`, versioned `v1` HMAC QR codes (`qr_payload` + `qr_token_hash`), `currency` on categories/orders/payments/commissions, and `StorageService` compensating cleanup.
- **Explicit Implementation Assumptions (`[Assumption]` — configurable defaults pending stakeholder confirmation):**
  1. Default reservation TTL: `RESERVATION_TTL_MINUTES=10`.
  2. Default currency: `DEFAULT_CURRENCY=ETB` (single platform currency across categories, orders, payments, commissions, reports, and SkyPay).
  3. Commission precedence: `EVENT > ORGANIZER > GLOBAL` with a seeded default `GLOBAL` rule.
  4. Post-approval edit lock: `PENDING_REVIEW` locked; once `APPROVED` with sales/holds, core metadata locked and capacity/quantity cannot drop below `sold + reserved`.
  5. Event suspension & reinstatement: blocks new sales, cancels unpaid holds, suspends `VALID` tickets; reinstatement restores only `SUSPENDED` tickets on `CONFIRMED` non-refunded orders.
  6. Late webhook after expiry: rejects if event `!= APPROVED` (`REFUND_REQUIRED`); otherwise fulfills if stock remains or marks `REFUND_REQUIRED` if sold out.
  7. Entrance check-in: lightweight Organizer web portal endpoint satisfies SRS §§4.4 & 5.
  8. Automated organizer payouts and automated external gateway refunds are excluded; `POST /admin/orders/:id/resolve-refund` records manual administrative settlement.
- **Open Questions & External Dependencies (`[Open-Question]` / `[External-Dep]`):**
  1. **`UR-01` (`[External-Dep]` Mandatory before Phase 7):** Official SkyPay API endpoints, credentials, initiation idempotency, webhook signature spec, and `VerifyPayment` lookup behavior.
  2. **`UR-02` (`[Open-Question]`):** Confirm `RESERVATION_TTL_MINUTES` default (10 vs 15 min) and `DEFAULT_CURRENCY` (`ETB` vs multi-currency).
  3. **`UR-05` (`[Open-Question]`):** Confirm commission precedence (`EVENT > ORGANIZER > GLOBAL`) and whether future effective-date scheduling is required.
  4. **`UR-07` (`[Open-Question]`):** Confirm whether material post-approval edits (`start_date`, `location`, `capacity`) before sales trigger mandatory admin re-approval (`PENDING_REVIEW`).
  5. **`UR-09` (`[Open-Question]`):** Confirm permanent event cancellation policy (`SUSPENDED -> CANCELLED`), customer refund request/approval rules, and financial refund SLA/fee policy.

---

## 20. IMPLEMENTATION ROADMAP

| Phase | Scope | Exit Criteria |
|---|---|---|
| **Phase 2** | Go repo, Gin, `slog`, config, `TransactionManager`, `golang-migrate` 18-table schema + triggers + indexes, Swagger scaffold, Angular workspace | All migrations up/down pass; DB constraint tests pass; `/health` + `/swagger` live |
| **Phase 3** | Auth (`FR-01`) & Admin User Management (`FR-02`) + Angular Auth & Route Guards | JWT + refresh rotation, RBAC & user deactivation tests pass |
| **Phase 4** | Organizer Profile, Secure Doc Storage & Admin Review (`FR-03`, `FR-04`, `FR-16`) | Approval/rejection notifications, private doc auth & magic-byte checks pass |
| **Phase 5** | Event CRUD, Media, Review, Suspension & Public Discovery (`FR-05`–`FR-07`) | All 12 SRS fields, filter queries, state machine & suspension tests pass |
| **Phase 6** | Ticket Categories, Capacity Trigger, Reservations & Expiry Sweeper (`FR-08`, `FR-09`) | `events.capacity` lock/trigger & 50-goroutine concurrency tests pass |
| **Phase 7** | Orders & SkyPay Integration (`FR-10`, `FR-11`) | MockSkyPay full lifecycle, idempotency, late-callback tests pass; swap in live SkyPay once UR-01 docs arrive |
| **Phase 8** | Electronic Tickets, QR PDF Download & Entrance Verification (`FR-12`) | PDF download with QR + entrance check-in tests pass |
| **Phase 9** | Commissions, Dashboards & All 8 SRS Reports + PDF/XLSX Export (`FR-13`–`FR-18`) | All 8 reports date-filtered & exported to PDF/Excel; dashboard KPIs verified |
| **Phase 10** | Angular Portal Completion & UI Integration | Full Customer, Organizer & Admin portals wired end-to-end |
| **Phase 11** | Full Security Hardening, E2E Suite, Docker Deployment & Demo Prep | Full test suite green; deployment & backup runbook verified |
