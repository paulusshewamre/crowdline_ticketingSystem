# Phase 1 Architecture, Database, and Requirements Review Report
## DAFTech Event Ticketing Management System

**Authoritative Business Reference:** [DAFTech_Event_Ticketing_System_Internship_SRS.pdf](file:///home/blart/Documents/Daftech/docs/DAFTech_Event_Ticketing_System_Internship_SRS.pdf)  
**Reviewed Document:** [phase-1-requirements-and-architecture.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture.md)  
**Coverage Matrix:** [requirements-coverage-matrix.md](file:///home/blart/Documents/Daftech/docs/requirements-coverage-matrix.md)  
**Corrected Baseline:** [phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture-final.md)  
**Unresolved Items:** [unresolved-requirements-and-decisions.md](file:///home/blart/Documents/Daftech/docs/unresolved-requirements-and-decisions.md)

> **Technology Stack Policy:** The intentional change from ASP.NET Core 9 / C# / Entity Framework Core (in the original SRS) to **Golang + Angular + PostgreSQL** is an approved project constraint and is **not** treated as a defect or inconsistency. All technical reviews evaluate the proposed design strictly against Golang, Angular, and PostgreSQL best practices while preserving all original DAFTech functional, business, and non-functional requirements.

---

## 1. Executive Summary

The original Phase 1 document ([phase-1-requirements-and-architecture.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture.md)) provides a **strong, well-structured starting foundation** for a Go + Angular + PostgreSQL modular monolith. Its core domain decomposition (users, organizer profiles, events, ticket categories, reservations, orders, payments, tickets, commissions, notifications, audit logs) and awareness of concurrency risks (atomic conditional inventory updates, server-side SkyPay verification, idempotency) are sound for an internship/university-scale production-grade system.

However, the Phase 1 document **cannot be approved for Phase 2 implementation without revisions**. Across **65 tracked SRS requirements**, **28 are Covered**, **19 are Partially Covered**, **13 are Missing**, **3 are Incorrect**, and **2 Require Clarification**.

### Most Critical Findings
1. **QR Code Retrieval Defect (`tickets.qr_token_hash`):** Storing only a one-way hash of the QR verification token makes it impossible to reconstruct and display/download the QR code when customers retrieve their purchased tickets.
2. **Missing Event Capacity Enforcement (`events.capacity`):** Category-level inventory is guarded, but nothing in the database schema, constraints, or locking strategy prevents `SUM(ticket_categories.total_quantity)` from exceeding `events.capacity`.
3. **Omitted SRS Reporting Suite & Exports:** The SRS explicitly specifies **8 named reports**, **date filtering**, and **PDF and Excel export**. Phase 1 reduced this to a generic placeholder (`FR-16` and `D-12`) and omitted PDF/Excel libraries from the Go stack.
4. **Missing Electronic Ticket Download:** SRS §4.4 requires customers to *view and download* purchased tickets; Phase 1 only covers viewing.
5. **Premature Commission & Currency Gaps (`orders` & `payments`):** `orders` requires `NOT NULL` `commission_amount` and `net_amount` on `PENDING` orders before payment succeeds (duplicating `commission_records`), while `payments` lacks `payment_reference` (internal reference sent to SkyPay), `currency`, and the partial unique indexes needed to enforce single-`SUCCESS` per order and provider-reference uniqueness.
6. **Delayed Webhook vs. Expired Reservation Bug:** Step 7 of the purchase workflow blindly decrements `reserved_quantity` upon payment confirmation; if the reservation already expired and released `reserved_quantity`, that update will crash on the `CHECK (reserved_quantity >= 0)` constraint or corrupt inventory.
7. **Service-Layer Transaction Management Gap:** The `Handler -> Service -> Repository` architecture does not define a `TransactionManager` / Unit-of-Work pattern for executing multi-repository updates inside a single atomic PostgreSQL transaction.
8. **Missing Admin User Management & Dashboard Specifications:** SRS §3 requires user management and §§4.8–4.9 specify exact dashboard KPIs that are absent from Phase 1 functional requirements and API endpoints.

---

## 2. Functional Requirements Review

### Summary of Alignment with Original SRS
- **Covered Well:** Organizer registration & approval (`FR-02`, `FR-03`), core event review workflow (`FR-04`, `FR-05`), reservation/order/payment separation (`FR-08`–`FR-11`), basic commission concepts (`FR-13`, `FR-14`), notifications (`FR-15`), and audit logging (`FR-17`).
- **Missing Functional Details:**
  - **Admin User Management (SRS §3):** Listed in UI scope (§3.2/§11), omitted from §5 Functional Requirements and §22 API endpoints.
  - **Event Approval Notification (SRS §4.3):** Present for organizers (§7.1 step 8), omitted from the event approval workflow (§7.2).
  - **Electronic Ticket Download (SRS §4.4):** Download capability (e.g., PDF ticket with embedded QR code) is absent.
  - **All 8 SRS Reports + Date Filtering + PDF/Excel Export (SRS §5):** Organizer, Event, Ticket Sales, Transaction, Revenue, Commission, Ticket Availability, and Event Performance reports are missing from §5 and §22.
  - **Dashboard KPIs (SRS §§4.8–4.9):** Specific required counts, breakdowns (successful/failed payments, pending/approved/rejected events, category sales, performance summaries) are not captured.
  - **Event Form Fields & Enumerations (SRS §4.2):** Event categories (`Concert`, `Festival`, `Exhibition`, `Sports`, `Conference`, `Other`), ticket package benefits (`description`), and required `Event Description` are under-specified, while `end_date NOT NULL` was added without SRS basis.
  - **Event Suspension Workflow (SRS §4.3):** `SUSPENDED` appears only as a status string without workflow, reason tracking, notifications, or impact rules on active reservations/tickets.
  - **Event Search/Filter Details (SRS §4.4):** Filtering by `category`, `date`, and `location` is omitted from API endpoint specs.

---

## 3. Architecture Review

### 3.1 Overall System Architecture
The **three-tier modular monolith** (Angular SPA + Go REST API + PostgreSQL) is well suited for a university/internship project:
- Avoids unnecessary microservices, message brokers, or distributed transaction complexity.
- Keeps deployment, testing, and demonstration realistic within an academic/internship timeline.
- Enforces clean separation: Angular never accesses PostgreSQL directly; all authorization and financial calculations occur in Go.

### 3.2 Backend Architecture (Golang)
- **Framework & ORM (`Gin` + `GORM` + `golang-migrate`):** Appropriate and productive. However:
  - **Critical Caveat:** `GORM` must **never** use `AutoMigrate` in production/staging; `golang-migrate` SQL migrations must remain the sole schema authority.
  - **Critical Gap — Cross-Repository Transactions:** Phase 1 isolates DB access in `repositories/`, but does not specify how a `service` coordinates multiple repositories (e.g., `PaymentRepo`, `OrderRepo`, `ReservationRepo`, `TicketCategoryRepo`, `CommissionRepo`, `TicketRepo`, `AuditRepo`) inside **one PostgreSQL transaction**. **Fix:** Introduce a `TransactionManager` (`WithinTransaction(ctx, fn)`) passing `*gorm.DB` via context or repository `WithTx(tx)` constructors.
  - **Raw SQL / Locking:** Critical inventory updates, `SELECT ... FOR UPDATE`, `FOR UPDATE SKIP LOCKED`, and multi-join analytical reports (the 8 SRS reports) should use explicit SQL / `gorm.Expr` / `clause.Locking` rather than naive ORM CRUD calls.
- **Missing Go Stack Components:**
  - **PDF generation** (`github.com/go-pdf/fpdf` or `github.com/johnfercher/maroto`) for downloadable electronic tickets and PDF reports.
  - **Excel export** (`github.com/xuri/excelize/v2`) for `.xlsx` reports.
  - **Structured logging** (`log/slog` in Go stdlib) with request ID correlation.
  - **Swagger/OpenAPI tooling** (`swaggo/swag` + `swaggo/gin-swagger`) explicitly integrated into the workflow (required by SRS §7–8).
- **Background Worker (`internal/jobs/`):**
  - Expiration worker must use a single-leader or row-locking query (`SELECT id FROM reservations WHERE status = 'ACTIVE' AND expires_at <= NOW() FOR UPDATE SKIP LOCKED LIMIT 100`) and run with graceful `context.Context` shutdown so it cannot double-release inventory or crash on server restart.

### 3.3 API Design & Error Handling
- **Missing Standard Envelopes:** Phase 1 omits standardized JSON error responses (`code`, `message`, `details`, `request_id`) and pagination envelopes (`data`, `pagination: { page, limit, total, total_pages }`).
- **Missing Endpoints in §22:**
  - Auth: `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me`
  - Admin Users: `GET /admin/users`, `PATCH /admin/users/:id/status`
  - Organizers: `GET /organizers/me`, `POST /organizers/me/documents`, `PATCH /admin/organizers/:id/reject`
  - Events: `POST /events/:id/submit`, `POST /events/:id/documents`, `POST /events/:id/images`, `PATCH /admin/events/:id/reject`, `PATCH /admin/events/:id/request-changes`, `PATCH /admin/events/:id/suspend`, `GET /events/:id/availability`
  - Reservations & Orders: `POST /reservations/:id/checkout`, `DELETE /reservations/:id`, `GET /orders/:id`
  - Payments: `POST /payments/skypay/callback` (webhook), `GET /payments/:id/verify`
  - Tickets: `GET /my-tickets/:id/download` (PDF), plus entrance check-in endpoint (`POST /tickets/verify`) if confirmed in scope
  - Commissions: `GET /admin/commission-rules`, `POST /admin/commission-rules`, `PATCH /admin/commission-rules/:id`
  - Dashboards & Reports: `GET /organizer/dashboard`, `GET /admin/dashboard`, `GET /organizer/reports/:type`, `GET /admin/reports/:type`
  - Notifications & Audit Logs: `GET /notifications`, `PATCH /notifications/:id/read`, `GET /admin/audit-logs`

### 3.4 Frontend Architecture (Angular)
- Feature modules (`Core`, `Shared`, `Authentication`, `Customer`, `Organizer`, `Admin`) are logical, **but**:
  - Must specify **lazy-loaded routes** (`loadChildren` / `loadComponent`) to fulfill SRS §6.2 ("Optimize Angular application loading").
  - Must specify HTTP interceptors for JWT attachment, 401 refresh/logout handling, and global error display.
  - Must include **Notifications UI** across Customer and Admin portals (currently only listed under Organizer in §3.2) and **Blob file download handling** for PDF tickets and PDF/Excel reports.

### 3.5 File Storage
- Section 9.5 shows external `FILE STORAGE` and §13.1 assumes external storage metadata. For a university/internship project, a Go `StorageService` interface backed by **local disk storage outside the public webroot** (with optional S3/MinIO adapter) is practical and avoids unnecessary cloud infrastructure while keeping private legal documents behind authenticated Go endpoints.

---

## 4. Database Design Review

### 4.1 Table-by-Table Evaluation (20 Proposed Tables)

| # | Table | SRS Required? | Verdict & Issues Found | Required Corrections |
|---|---|---|---|---|
| 1 | `users` | Yes | **Good, minor additions.** | Add `CHECK (role IN ('ADMIN','ORGANIZER','CUSTOMER'))`; index `role`, `is_active`. |
| 2 | `organizer_profiles` | Yes | **Missing `updated_at` & contact validation.** | Add `updated_at TIMESTAMPTZ NOT NULL`; enforce `CHECK (approval_status IN ('PENDING','APPROVED','REJECTED'))`; validate contact info (`contact_email` or `contact_phone`). |
| 3 | `organizer_documents` | Yes | **Missing `file_size` and `NOT NULL` on `mime_type`.** | Make `mime_type VARCHAR(100) NOT NULL`, add `file_size BIGINT NOT NULL CHECK (file_size > 0)`. |
| 4 | `events` | Yes | **Multiple issues:** `end_date NOT NULL` not in SRS; `description` nullable; missing `reviewed_at`; missing suspension metadata; missing capacity/category constraints & indexes. | Change `end_date` to `NULL` (optional proposal); make `description NOT NULL`; add `reviewed_at TIMESTAMPTZ NULL`, `suspended_at TIMESTAMPTZ NULL`, `suspended_by UUID NULL`, `suspension_reason TEXT NULL`; add `CHECK (capacity > 0)` and category validation; add indexes for public browsing. |
| 5 | `event_documents` | Yes | **Missing `file_size`, `mime_type` nullable.** | Make `mime_type NOT NULL`, add `file_size BIGINT NOT NULL CHECK (file_size > 0)`. |
| 6 | `event_images` | Yes | **Missing `file_name`, `mime_type`, `file_size`, single-primary constraint.** | Add `file_name`, `mime_type`, `file_size`, and partial unique index `UNIQUE (event_id) WHERE is_primary = TRUE` so an event cannot have multiple primary images. |
| 7 | `ticket_categories` | Yes | **Missing `updated_at`, capacity sum enforcement.** | Add `updated_at TIMESTAMPTZ NOT NULL`; enforce `UNIQUE (event_id, name)` (or case-insensitive uniqueness); enforce `SUM(total_quantity) <= events.capacity` via `events` row lock + DB trigger. |
| 8 | `reservations` | Yes | **Missing `updated_at` & expiration index.** | Add `updated_at TIMESTAMPTZ NOT NULL`; add partial index `ON reservations (expires_at) WHERE status = 'ACTIVE'` for fast worker polling and `INDEX (customer_id, status)`. |
| 9 | `reservation_items` | Yes | **Good, minor unique constraint.** | Add `UNIQUE (reservation_id, ticket_category_id)` and `CHECK (unit_price >= 0)` + `CHECK (quantity > 0)`. |
| 10 | `orders` | Yes | **Redundant & premature `commission_amount` / `net_amount`.** | Keep `subtotal` (or `total_amount`) & `currency` on `orders`; **remove `commission_amount` and `net_amount` from `orders`** (use `commission_records` as single source of truth after confirmed payment), or make them nullable until confirmation. Add `updated_at TIMESTAMPTZ NOT NULL` and indexes on `(customer_id, created_at DESC)` and `(event_id, status)`. |
| 11 | `order_items` | Yes | **Good, minor constraints.** | Add `UNIQUE (order_id, ticket_category_id)`, `CHECK (quantity > 0)`, `CHECK (unit_price >= 0)`, `CHECK (line_total = quantity * unit_price)`. |
| 12 | `payments` | Yes | **Missing `payment_reference`, `currency`, partial unique indexes, & provider payload.** | Add `payment_reference VARCHAR(100) UNIQUE NOT NULL`, `currency VARCHAR(3) NOT NULL`, `failure_reason TEXT NULL`, `raw_provider_payload JSONB NULL`. Add partial unique index `UNIQUE (provider, provider_reference) WHERE provider_reference IS NOT NULL` and `UNIQUE (order_id) WHERE status = 'SUCCESS'`. |
| 13 | `tickets` | Yes | **CRITICAL: `qr_token_hash` only makes QR rendering impossible; lacks duplicate-issuance guard.** | Replace or pair `qr_token_hash` with a cryptographically signed/verifiable `qr_payload TEXT UNIQUE NOT NULL` (or HMAC-signed ticket code) so the backend/UI can render QR codes on view/download; add `ticket_sequence INTEGER NOT NULL` + `UNIQUE (order_item_id, ticket_sequence)` to guarantee exact ticket count per `order_item`. |
| 14 | `commission_rules` | Yes | **Missing scope integrity CHECK & overlap prevention.** | Add `updated_at TIMESTAMPTZ NOT NULL`; add `CHECK` tying `scope_type` (`GLOBAL`/`ORGANIZER`/`EVENT`) to exact non-null/null FKs (`organizer_id`, `event_id`); add partial unique/exclusion protection against overlapping active rules for the same scope. |
| 15 | `commission_records` | Yes | **Good.** | Ensure `ON DELETE RESTRICT` on `order_id` and `commission_rule_id`; add `CHECK (gross_amount >= 0 AND commission_amount >= 0 AND organizer_net_amount >= 0)`. |
| 16 | `notifications` | Yes | **Good, missing index.** | Add index `ON notifications (user_id, is_read, created_at DESC)`. |
| 17 | `audit_logs` | Yes | **Good, missing indexes.** | Add indexes on `(entity_type, entity_id, created_at DESC)` and `(user_id, created_at DESC)`. |
| 18 | `refresh_tokens` | Proposed (not explicit in SRS) | **Acceptable security proposal, missing index.** | Add index `ON refresh_tokens (user_id)` and `(expires_at)`. Clarify cookie vs token storage. |
| 19 | `event_reviews` | Proposed (overlaps `audit_logs` + `events`) | **Optional/Redundant.** | Keep only if multi-round `CHANGES_REQUESTED` history needs dedicated structured UI; if kept, treat `events.rejection_reason`/`reviewed_by`/`reviewed_at` as latest-state cache or remove `events.rejection_reason` to avoid drift. |
| 20 | `organizer_reviews` | Proposed (overlaps `audit_logs` + `organizer_profiles`) | **Optional/Redundant.** | Same as `event_reviews` — optional for review timeline; overlaps `audit_logs` and `organizer_profiles` review fields. |

### 4.2 ER Relationship & Schema Integrity Issues
- **Missing `commission_rules` -> `users` or `events` CHECK:** Currently the ER diagram draws `ORGANIZER_PROFILES ||--o{ COMMISSION_RULES` and `EVENTS ||--o{ COMMISSION_RULES` without showing that `GLOBAL` rules have *neither* parent (`organizer_id IS NULL AND event_id IS NULL`), and `ORGANIZER` vs `EVENT` are mutually exclusive.
- **Missing Foreign Key `ON DELETE` Policies:** Financial tables (`orders`, `order_items`, `payments`, `tickets`, `commission_records`, `commission_rules`, `events`, `ticket_categories`, `organizer_profiles`) must explicitly use `ON DELETE RESTRICT` so accidental cascading deletes can never wipe out financial history.
- **Zero Indexes Defined:** Section 6 claims query optimization and indexing, yet §14 and §17 define no indexes beyond `UNIQUE` constraints.

---

## 5. Business Logic Review

### 5.1 Ticket Inventory & Capacity
- **Category Inventory:** `AVAILABLE = total_quantity - sold_quantity - reserved_quantity` with `CHECK (sold_quantity + reserved_quantity <= total_quantity)` is solid.
- **Missing Event Capacity Guard:** SRS §4.5 requires preventing purchases exceeding *approved event capacity*. If an event has `capacity = 500` and 3 categories each have `total_quantity = 250`, the category check alone allows selling 750 tickets. **Fix:** Lock the `events` row (`SELECT capacity FROM events WHERE id = $1 FOR UPDATE`) whenever creating/updating `ticket_categories` and enforce `SUM(total_quantity) <= events.capacity` (backed by a PostgreSQL constraint trigger).

### 5.2 Reservations & Expiration
- **10-Minute Duration:** Proposed design decision, not in SRS. Must be configurable via environment/config.
- **Failure vs. Retry Contradiction:** SRS §4.5 says *"Release reserved tickets when payment fails or expires."* Phase 1 §14.12 allows multiple payment attempts per order. **Reconciliation needed:** Either (a) release reservation immediately when payment fails/cancels (requiring a new reservation to retry), OR (b) allow retries within the active reservation window and release immediately only if the user explicitly cancels or `expires_at` elapses. Must be confirmed in unresolved decisions.

### 5.3 SkyPay Payment Integration
- Phase 1 appropriately avoids inventing SkyPay endpoints, headers, or signature schemes.
- **Unknowns Requiring Official SkyPay Documentation:**
  1. Base URLs (sandbox vs production) and API authentication mechanism (API key, Bearer token, HMAC secret).
  2. Payment initiation request/response schema and checkout redirect/URL mechanism.
  3. Webhook/callback payload format, HTTP headers, signature verification algorithm, and retry schedule.
  4. Server-to-server transaction verification endpoint and status enum mapping (`SUCCESS`, `PENDING`, `FAILED`, `CANCELLED`).
  5. Supported currencies, timeout behavior, and refund API availability (if any).
- **Critical Concurrency Edge Case (Late Callback After Expiration):**
  - If a customer's reservation expires at `T+10m` (worker marks `EXPIRED` and decrements `reserved_quantity`), and SkyPay delivers a delayed `SUCCESS` callback at `T+11m`, the confirmation transaction **must not** blindly decrement `reserved_quantity`.
  - **Required Flow:** Lock `reservation` and `ticket_categories` (`FOR UPDATE`). If `reservation.status == 'ACTIVE'`, convert `reserved_quantity -> sold_quantity`. If `reservation.status == 'EXPIRED'`, check whether unallocated `available_quantity >= qty` still exists: if yes, allocate directly (`sold_quantity += qty`) and confirm; if sold out, mark `orders.status = 'REQUIRES_REFUND'` (or `PAYMENT_RECEIVED_EXPIRED`), record the payment, alert administrators, and do **not** oversell!

### 5.4 Electronic Ticket Generation
- Ticket generation strictly inside the verified-payment transaction is correct.
- **Bug Fixed:** `qr_token_hash` alone cannot render a QR code when viewing/downloading tickets later. Store a signed/opaque `qr_payload` (e.g., `ticket_number + "." + HMAC-SHA256(secret, ticket_id|ticket_number)`) and hash it or verify the HMAC directly at entrance check-in.

### 5.5 Commissions
- `Event > Organizer > Global` precedence is a **proposed design decision**, not stated in the SRS.
- **Critical Gap:** What happens if an admin hasn't configured any `GLOBAL` commission rule yet when a purchase occurs? The system must either require a seeded default global rate (e.g., 0% or configured startup rate) or block event publication/checkout until a global commission rate exists.
- Remove duplicate `commission_amount` / `net_amount` from `PENDING` `orders`; record finalized amounts in `commission_records` only upon verified payment success.

### 5.6 Deletion & Cancellation
- Financial and transactional records (`orders`, `payments`, `tickets`, `commission_records`) must **never** be hard-deleted (`ON DELETE RESTRICT`).
- Deleting an event or ticket category must be blocked if any orders, reservations, or issued tickets reference it; allow soft deactivation (`is_active = false`) or administrative suspension (`SUSPENDED`) instead.
- Cancellation/refund policies for paid orders and suspended events are **not specified in the SRS** and require business clarification.

---

## 6. Security Review

| Area | Phase 1 Status | Gaps & Required Protections |
|---|---|---|
| **Authentication & JWT** | bcrypt + JWT + `refresh_tokens` proposed | Refresh-token transport (HttpOnly cookie vs JSON body) and token rotation/reuse detection are undefined. |
| **CSRF & XSS** | Omitted from §21 (required by SRS §6.1) | Add explicit XSS defenses (Angular template sanitization, CSP headers, `X-Content-Type-Options: nosniff`) and CSRF defenses (SameSite cookies + CSRF token if cookies carry refresh tokens). |
| **HTTPS / TLS** | Omitted from §21 (required by SRS §6.1) | Mandate TLS termination + HSTS in production; never send JWTs or callbacks over plaintext HTTP. |
| **Authorization (RBAC & Ownership)** | Enforced in Go backend | Enforce object-level ownership (`organizer_id = auth_organizer_id`, `customer_id = auth_user_id`) on every query, including private document downloads (`organizer_documents`, `event_documents`). |
| **File Uploads** | MIME + size + safe names noted | Must validate **file magic bytes** (not only extension/`Content-Type`), enforce strict max sizes, store outside webroot, and block unauthenticated access to legal permits. |
| **Rate Limiting** | Listed only as middleware bullet | Explicitly apply stricter rate limits to `POST /auth/login`, `POST /auth/register`, `POST /reservations`, `POST /payments`, and webhook endpoints. |
| **QR Token Security** | Hash only (broken for display) | Sign QR payloads with HMAC-SHA256 / secret so tickets cannot be forged or enumerated sequentially. |
| **SkyPay Security** | Server-side verification mandated | Verify webhook signatures/shared secrets, validate `amount` and `currency` against `orders`, enforce idempotency, and keep secrets solely in Go environment variables. |

---

## 7. Missing Requirements Summary

1. Admin user management functional requirement & REST endpoints (SRS §3).
2. Event approval/rejection/correction notification to organizers in workflow §7.2 (SRS §4.3).
3. Electronic ticket download capability (PDF) (SRS §4.4).
4. All 8 named SRS reports: Organizer, Event, Ticket Sales, Transaction, Revenue, Commission, Ticket Availability, Event Performance (SRS §5).
5. Date filtering across all reports (SRS §5).
6. Report export to PDF and Excel + corresponding Go libraries (SRS §§5, 7).
7. Specific Admin Dashboard and Organizer Dashboard KPIs (SRS §§4.8–4.9).
8. Event category enumeration (`Concert`, `Festival`, `Exhibition`, `Sports`, `Conference`, `Other`) and Ticket Package benefits documentation (SRS §4.2).
9. Event suspension workflow, metadata columns, and active-reservation/order impact handling (SRS §4.3).
10. Event search/filter query parameters (`category`, `date`, `location`) & supporting DB indexes (SRS §4.4, §6.2).
11. Security & Performance NFR specifics: XSS, CSRF, HTTPS, pagination contract, Angular lazy-loading, structured logging, Swagger generation in roadmap (SRS §§6–8).

---

## 8. Inconsistencies Within Phase 1

1. **Table of Contents vs. Section Numbers:** TOC lists `#12 Technology Stack` through `#26 Verification`, but body skips `#12 Technology Stack` and numbers `#12 Project Directory Structure` through `#26` (off-by-one from §12–§25).
2. **`D-01` and `D-02` Open Decisions:** Phase 1 asks whether Go and Angular are approved, whereas the project directive explicitly locks in Go, Angular, and PostgreSQL.
3. **Entrance Verification Contradiction:** §3.3 places *"Real-time entrance scanning"* out of scope, yet §14.13 includes `tickets.checked_in_at` and `USED` status, SRS §4.4 requires *"QR code for verification at the event entrance"*, and SRS §5 requires an *Event Performance Report* measuring *"attendance performance."*
4. **`orders.currency` vs. `payments`:** §19 requires verifying payment amounts and currencies, but `payments` has no `currency` column.
5. **Unapproved Organizer Event Creation:** SRS §4.2 says *"Approved organizers must be able to register and manage events"*; Phase 1 §7.1/BR-01 only forbids *submitting* events for public review.
6. **Provider-Scoped Uniqueness Claim vs. Schema:** §17.1 says provider references must have a provider-scoped unique constraint, but §14.12 omits it from `payments`.
7. **Review Tables vs. Parent Columns & Audit Logs:** `event_reviews`/`organizer_reviews` duplicate latest-review columns on `events`/`organizer_profiles` and `audit_logs` events without specifying a single source of truth.

---

## 9. Unverified Assumptions Classification

| Assumption / Design Item | Classification | Notes |
|---|---|---|
| Organizer registration requires admin approval before publishing events | **1. Explicitly specified in original SRS** | SRS §4.1 & §4.3 |
| Event categories include Concert, Festival, Exhibition, Sports, Conference, others | **1. Explicitly specified in original SRS** | SRS §4.2 |
| Ticket categories include Normal, VIP, VVIP, others with package description, price, quantity | **1. Explicitly specified in original SRS** | SRS §4.2 |
| Electronic tickets have unique ticket number and QR code for entrance verification | **1. Explicitly specified in original SRS** | SRS §4.4 |
| Ticket issuance must rely on verified SkyPay confirmation, not browser response | **1. Explicitly specified in original SRS** | SRS §4.6 |
| Reports support date filtering and export to PDF and Excel | **1. Explicitly specified in original SRS** | SRS §5 |
| Customer user role and accounts exist for browsing, purchasing, and accessing tickets | **2. Reasonably implied by original SRS** | SRS §3 & §4.4 strongly imply registered customer accounts; guest checkout is not mentioned |
| Unapproved organizers cannot create draft events (blocked until approved) | **2. Reasonably implied by original SRS** | SRS §4.2 ("Approved organizers must be able to register and manage events") |
| Audit logging covers admin approvals, suspensions, and financial/commission actions | **2. Reasonably implied by original SRS** | SRS §6.1 ("important administrative and financial activities") |
| Go (`Gin`, `GORM`, `golang-migrate`, `excelize`, `fpdf`/`maroto`) + Angular + PostgreSQL | **3. Proposed design decision** | Tech stack (Go + Angular + PostgreSQL) is locked by project mandate; library choices are engineering proposals |
| Separate `refresh_tokens`, `event_reviews`, and `organizer_reviews` tables | **3. Proposed design decision** | Not required by SRS; optional architectural enhancements |
| Configurable 10-minute reservation expiration | **4. Not specified and requires clarification** | SRS requires temporary reservations & expiry release, but gives no duration |
| Commission precedence (`Event > Organizer > Global`) and effective-date scheduling | **4. Not specified and requires clarification** | SRS supports platform, organizer, and event rates, but omits conflict precedence |
| Separate `publication_status` (`UNPUBLISHED`/`PUBLISHED`) after admin `APPROVED` | **4. Not specified and requires clarification** | SRS §4.3 implies approved events become publicly available for sales |
| Editing an already approved/published event (allowed vs requires re-approval) | **4. Not specified and requires clarification** | Not addressed in SRS |
| Payment failure: immediate reservation release vs retry window until expiration | **4. Not specified and requires clarification** | SRS §4.5 says release when payment fails or expires; retry UX is unspecified |
| Event suspension/cancellation impact on sold tickets and refunds | **4. Not specified and requires clarification** | SRS requires admin suspension, omits refund/compensation workflow |
| Organizer payout/settlement process | **4. Not specified and requires clarification** | SRS covers net revenue & commissions, omits actual payout disbursement |
| Entrance QR verification endpoint/UI scope (admin/organizer scanner vs out of scope) | **4. Not specified and requires clarification** | Needed to resolve §3.3 vs SRS §4.4 / §5 attendance report |
| Supported currency (e.g., ETB only vs multi-currency) | **4. Not specified and requires clarification** | SRS does not specify currency; Phase 1 example uses ETB |
| Document/image upload limits, allowed formats, and mandatory organizer fields | **4. Not specified and requires clarification** | SRS requires legal documents & promotional images without format/size rules |
| Official SkyPay API endpoints, auth, callback signatures, and verification contract | **4. Not specified and requires clarification** | Must be obtained from DAFTech / SkyPay documentation |

---

## 10. Recommended Corrections (Prioritized)

1. **Fix Critical Schema & Concurrency Bugs:**
   - Replace/augment `tickets.qr_token_hash` with verifiable signed `qr_payload` + `ticket_sequence` uniqueness.
   - Enforce `SUM(ticket_categories.total_quantity) <= events.capacity` via `events` row locking + PostgreSQL trigger.
   - Fix `payments` (`payment_reference`, `currency`, partial unique indexes for `(provider, provider_reference)` and one `SUCCESS` per `order_id`), fix `orders` (remove premature `NOT NULL` commission columns), and add late-callback handling on expired reservations.
   - Fix `events` (`end_date` nullable, `description NOT NULL`, `reviewed_at`, suspension columns) and add `updated_at` + PostgreSQL indexes across tables.
2. **Add Missing SRS Functional & Reporting Requirements:**
   - Add Admin User Management, all 8 SRS reports with date filtering and PDF/Excel exports, Electronic Ticket PDF download, Organizer/Admin Dashboard KPIs, event suspension workflow, and §7.2 organizer notification.
3. **Strengthen Backend & Security Design:**
   - Add `TransactionManager` for atomic cross-repository transactions.
   - Add XSS, CSRF, HTTPS/TLS, rate-limiting targets, magic-byte upload validation, private document authorization, Swagger/OpenAPI integration, and Angular lazy loading.
4. **Update Phase 1 Baseline & Resolve Open Questions:**
   - All technical corrections are incorporated into [phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture-final.md).
   - Business/external uncertainties are tracked in [unresolved-requirements-and-decisions.md](file:///home/blart/Documents/Daftech/docs/unresolved-requirements-and-decisions.md).

---

## 11. Final Assessment

- **Verdict on Original Phase 1 Document ([phase-1-requirements-and-architecture.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture.md)):** **NOT APPROVED AS-IS (Approved With Mandatory Revisions).** While the overall Go + Angular + PostgreSQL modular monolith direction is sound, implementing the original Phase 1 draft directly would introduce critical QR-code rendering and event-capacity bugs, omit 13 explicit SRS requirements (notably the 8 reports, PDF/Excel exports, and ticket downloads), and leave inventory/payment edge cases unsafe.
- **Readiness After Applying Corrected Baseline ([phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase-1-requirements-and-architecture-final.md)):** Ready to begin **Phase 2 (Go Project Setup, PostgreSQL Migrations, and Core Auth/User Foundation)** immediately, provided the blocking business/SkyPay clarifications in [unresolved-requirements-and-decisions.md](file:///home/blart/Documents/Daftech/docs/unresolved-requirements-and-decisions.md) are confirmed with DAFTech before implementing the respective downstream phases (Event Lifecycle, Reservation/Payment/SkyPay, Commission, and Entrance Verification).
