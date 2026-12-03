# Phase 1 Final Decisions Register
## DAFTech Event Ticketing Management System

**Baseline Document:** [phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-requirements-and-architecture-final.md)  
**Issue Resolution Report:** [PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md](file:///home/blart/Documents/Daftech/docs/phase1/PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md)  
**Authoritative Business Reference:** [DAFTech_Event_Ticketing_System_Internship_SRS.pdf](file:///home/blart/Documents/Daftech/docs/phase1/DAFTech_Event_Ticketing_System_Internship_SRS.pdf)  
**Prior Evaluation Inputs:** [phase-1-review-report.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-review-report.md) *(historical initial-draft review; superseded)*

This register records every architectural, database, requirement, and scope decision made to resolve all actionable issues from the Phase 1 review and finalize an implementation-ready baseline.

---

## Summary of Decisions

| ID | Topic | Source Classification |
|---|---|---|
| **DEC-01** | Technology Stack Lock (Golang + Angular + PostgreSQL) | Engineering Judgment (Project Mandate) |
| **DEC-02** | Cross-Repository `TransactionManager` Pattern | Engineering Judgment |
| **DEC-03** | Single `events.status` Lifecycle (Removing Split Review/Publication) | Original SRS |
| **DEC-04** | Event `end_date` Optional (`NULL`) & `description` Required (`NOT NULL`) | Original SRS |
| **DEC-05** | Consolidate `event_reviews` & `organizer_reviews` into `audit_logs` + Parent Fields | Engineering Judgment |
| **DEC-06** | `events.capacity` Enforcement via Row Lock + PostgreSQL Trigger | Original SRS + Engineering Judgment |
| **DEC-07** | Downloadable QR Codes via Signed `qr_payload` + `qr_token_hash` | Original SRS + Engineering Judgment |
| **DEC-08** | Remove Premature Commission Columns from `orders`; `commission_records` as Single Source | Original SRS + Engineering Judgment |
| **DEC-09** | `payments` References, Currency, Partial Unique Indexes & Idempotency | Original SRS + Engineering Judgment |
| **DEC-10** | Immediate Inventory Release on Terminal Payment Failure/Cancellation | Original SRS |
| **DEC-11** | Delayed SkyPay Callback Handling After Reservation Expiration | Engineering Judgment + Implementation Assumption |
| **DEC-12** | SkyPay Integration Boundary (`PaymentGateway` Interface & External Dependency) | External Dependency |
| **DEC-13** | Configurable 10-Minute Reservation Expiration (`RESERVATION_TTL_MINUTES`) | Implementation Assumption |
| **DEC-14** | Commission Precedence (`EVENT > ORGANIZER > GLOBAL`) & Seeded Global Default | Implementation Assumption |
| **DEC-15** | Entrance QR Check-In Endpoint in Organizer Portal & Attendance Reporting | Original SRS + Engineering Judgment |
| **DEC-16** | All 8 SRS Reports, Date Filtering & PDF/Excel Export Libraries | Original SRS + Engineering Judgment |
| **DEC-17** | Admin User Management & Organizer/Admin Dashboard Endpoints | Original SRS |
| **DEC-18** | Unapproved Organizers Blocked from Event Creation & Submission | Original SRS |
| **DEC-19** | Post-Approval Event Editing Restrictions & Event Suspension Behavior | Implementation Assumption |
| **DEC-20** | Customer Account Required for Checkout (`customer_id NOT NULL`) | Original SRS |
| **DEC-21** | Automated Organizer Payouts & Gateway Refunds Excluded from Scope | Implementation Assumption |
| **DEC-22** | Configurable Single Platform Currency (`DEFAULT_CURRENCY=ETB`) | Implementation Assumption |
| **DEC-23** | Token Lifecycle (In-Memory JWT + `HttpOnly` Refresh Cookie) & XSS/CSRF/HTTPS | Original SRS + Engineering Judgment |
| **DEC-24** | Upload Validation (Magic Bytes, Size Caps) & Private Local File Storage | Original SRS + Engineering Judgment |
| **DEC-25** | Global Lock Hierarchy & Graceful Sweeper Shutdown | Engineering Judgment |
| **DEC-26** | Single Pending Payment Per Order, Scoped Idempotency & `orders.status = 'EXPIRED'` | Original SRS + Engineering Judgment |
| **DEC-27** | Repository Interfaces, Resource Delete/Detail APIs & PostgreSQL FK Indexing | Engineering Judgment |
| **DEC-28** | Suspended Event Late-Payment Guard & Selective Ticket Reinstatement | Original SRS + Engineering Judgment |
| **DEC-29** | Refresh Token `family_id` Reuse Detection & Immediate User Deactivation (`token_version`) | Original SRS + Engineering Judgment |
| **DEC-30** | SkyPay Ambiguous Initiation (`INITIATING` / `INITIATION_UNKNOWN`) & `POST /payments/:id/verify` | External Dependency + Engineering Judgment |
| **DEC-31** | Ticket Category Soft Deactivation (`is_active`) vs. Historical-Ref-Free Physical Delete | Original SRS + Engineering Judgment |
| **DEC-32** | Append-Only `audit_logs` Role/Trigger Protection & Storage Compensation Protocol | Engineering Judgment |
| **DEC-33** | Administrative Manual Refund Resolution (`REFUND_REQUIRED -> REFUNDED`) & Open Questions | Implementation Assumption + Open Question |

---

## Detailed Decisions

### DEC-01: Technology Stack Lock (Golang + Angular + PostgreSQL)
- **Problem Identified:** Initial Phase 1 listed `D-01` (Go) and `D-02` (Angular) as open questions, while the original SRS specified ASP.NET Core 9 / C#.
- **Final Decision:** Locked **Golang** (Gin, GORM, `golang-migrate`, `go-playground/validator`, `slog`, `swaggo`, `maroto`/`fpdf`, `excelize`, `go-qrcode`), **Angular** (TypeScript, Tailwind CSS, Chart.js), and **PostgreSQL**, using actively supported upstream/LTS releases vetted at Phase 2 setup rather than brittle pinned patch versions. Disabled GORM `AutoMigrate` in production.
- **Reason:** Project directive intentionally replaces ASP.NET Core 9 with Golang while retaining Angular and PostgreSQL. Choosing practical, cohesive Go libraries enables clean implementation by a student/internship team without microservices overhead.
- **Classification:** Engineering Judgment (per intentional project stack mandate).

### DEC-02: Cross-Repository `TransactionManager` Pattern
- **Problem Identified:** The `Handler -> Service -> Repository` layering in the initial draft lacked a mechanism to coordinate multiple repositories inside one PostgreSQL ACID transaction.
- **Final Decision:** Introduce `TransactionManager.WithinTransaction(ctx, fn)` propagating `*gorm.DB` transaction handles via `context.Context` (`database.DBFromContext`).
- **Reason:** Prevents partial writes across reservations, inventory updates, orders, payments, commissions, tickets, and audit logs.
- **Classification:** Engineering Judgment.

### DEC-03: Single `events.status` Lifecycle (Removing Split Review/Publication)
- **Problem Identified:** Initial Phase 1 split `events` into `review_status` and `publication_status` (`UNPUBLISHED`, `PUBLISHED`, `SUSPENDED`, `ENDED`), introducing an organizer-controlled publish step absent from the SRS.
- **Final Decision:** Replace both columns with a single `events.status` column (`DRAFT`, `PENDING_REVIEW`, `CHANGES_REQUESTED`, `APPROVED`, `REJECTED`, `SUSPENDED`) plus `published_at` set automatically upon `APPROVED`, and `suspended_by`/`suspended_at`/`suspension_reason` for suspension.
- **Reason:** Directly matches SRS §4.3: *"Only approved events become publicly available for ticket sales"* and *"The administrator must be able to suspend an event when necessary."* Eliminates state-sync bugs between two status columns.
- **Classification:** Original SRS.

### DEC-04: Event `end_date` Optional (`NULL`) & `description` Required (`NOT NULL`)
- **Problem Identified:** Initial Phase 1 made `events.end_date NOT NULL` (not requested in SRS §4.2) and `events.description NULL` (explicitly required in the SRS §4.2 event form).
- **Final Decision:** Make `events.description NOT NULL`, keep `events.start_date NOT NULL` (SRS Event Date), and make `events.end_date TIMESTAMPTZ NULL` with `CHECK (end_date IS NULL OR end_date >= start_date)`. Enforce SRS category values (`CONCERT`, `FESTIVAL`, `EXHIBITION`, `SPORTS`, `CONFERENCE`, `OTHER`) and require `ticket_categories.description NOT NULL` (Ticket Package benefits).
- **Reason:** Aligns the schema strictly with all 12 event form fields in SRS §4.2 while optionally accommodating multi-day events without blocking single-start-time forms.
- **Classification:** Original SRS.

### DEC-05: Consolidate `event_reviews` & `organizer_reviews` into `audit_logs` + Parent Review Fields
- **Problem Identified:** Tables 19 & 20 (`event_reviews`, `organizer_reviews`) duplicated review fields on `events`/`organizer_profiles` and review actions already logged in `audit_logs`.
- **Final Decision:** Remove `event_reviews` and `organizer_reviews`, finalizing an **18-table schema**. Latest decision/comments/reviewer/timestamp live on `organizer_profiles` and `events`, and full multi-round history is preserved chronologically in `audit_logs` (`details` JSONB).
- **Reason:** Eliminates schema redundancy and data-drift risk while preserving full auditability and multi-round review history.
- **Classification:** Engineering Judgment.

### DEC-06: `events.capacity` Enforcement via Row Lock + PostgreSQL Trigger
- **Problem Identified:** Initial design checked per-category `total_quantity` but had no lock or DB constraint enforcing `SUM(ticket_categories.total_quantity) <= events.capacity` (required by SRS §4.5).
- **Final Decision:** Lock the parent `events` row (`SELECT capacity FROM events WHERE id = $1 FOR UPDATE`) in Go services when creating/updating ticket categories or event capacity, backed by a PostgreSQL `enforce_event_capacity` trigger and `CHECK (sold_quantity + reserved_quantity <= total_quantity)`.
- **Reason:** Prevents race conditions across concurrent category edits and guarantees ticket inventory never exceeds approved event attendance capacity.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-07: Downloadable QR Codes via Signed `qr_payload` + `qr_token_hash`
- **Problem Identified:** Initial `tickets` table stored only `qr_token_hash`, making it impossible to reconstruct and display/download the QR code later when customers view/download tickets (SRS §4.4).
- **Final Decision:** Generate an HMAC-SHA256 signed `qr_payload` (`v1.<ticket_number>.<hmac>`) stored in `tickets.qr_payload` (`UNIQUE NOT NULL`) alongside its SHA-256 digest `qr_token_hash` (`UNIQUE NOT NULL`) and `ticket_sequence` (`UNIQUE (order_item_id, ticket_sequence)`). Key-version prefix (`v1`) + `QR_HMAC_SECRETS` rotation list allow secret rotation without invalidating issued `VALID` tickets; `HMAC-SHA256` provides integrity/authenticity (not encryption) so payloads carry only non-sensitive IDs.
- **Reason:** Enables reliable HTML QR rendering and PDF ticket downloads (`FR-12`), prevents ticket forgery, supports fast indexed verification lookups, and enforces exact per-item ticket count.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-08: Remove Premature Commission Columns from `orders`; `commission_records` as Single Source
- **Problem Identified:** Initial `orders` required `NOT NULL` `commission_amount` and `net_amount` at `PENDING` order creation, duplicating `commission_records` and computing commissions on unpaid/failed orders.
- **Final Decision:** Store `total_amount` and `currency` on `orders`; calculate and insert `commission_records` (`gross_amount`, `commission_rate`, `commission_amount`, `organizer_net_amount`) exclusively inside the verified-payment confirmation transaction (`ON DELETE RESTRICT`).
- **Reason:** Matches SRS §4.7 (*"calculate commission for every successful transaction"*) and ensures single-source-of-truth financial integrity.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-09: `payments` References, Currency, Partial Unique Indexes & Idempotency
- **Problem Identified:** `payments` lacked `payment_reference` (SRS §4.6), `currency`, `failure_reason`, `raw_provider_payload`, and the partial unique constraints needed to stop duplicate processing; additionally, global `idempotency_key` uniqueness risked cross-order collisions and multiple concurrent `PENDING` payments on one order risked double SkyPay charges.
- **Final Decision:** Add `payment_reference VARCHAR(100) UNIQUE NOT NULL`, `currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$')`, `failure_reason TEXT NULL`, `raw_provider_payload JSONB NULL`, order-scoped `UNIQUE (order_id, idempotency_key)`, plus partial unique indexes `uq_payments_provider_ref` (`(provider, provider_reference) WHERE provider_reference IS NOT NULL`), `uq_payments_one_pending_per_order` (`(order_id) WHERE status IN ('INITIATING','PENDING','INITIATION_UNKNOWN')`), and `uq_payments_one_success_per_order` (`(order_id) WHERE status = 'SUCCESS'`).
- **Reason:** Satisfies SRS §§4.6 and 6.3 duplicate-transaction prevention at the PostgreSQL level, prevents double-charge tabs, and enables currency/amount verification against `orders`.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-10: Immediate Inventory Release on Terminal Payment Failure/Cancellation
- **Problem Identified:** SRS §4.5 says *"Release reserved tickets when payment fails or expires"*, whereas initial Phase 1 allowed multiple payment attempts on an `ACTIVE` reservation without specifying failure release behavior.
- **Final Decision:** When a customer cancels or SkyPay verification returns terminal `FAILED` / `CANCELLED`, immediately mark `payments` failed/cancelled, mark `orders` `FAILED`/`CANCELLED`, mark `reservations` `CANCELLED`, and decrement `reserved_quantity` in one atomic transaction. Customers wishing to retry start a new reservation.
- **Reason:** Strictly obeys SRS §4.5, prevents lingering holds after failed payments, and keeps the reservation-order-payment state machine unambiguous.
- **Classification:** Original SRS.

### DEC-11: Delayed SkyPay Callback Handling After Reservation Expiration
- **Problem Identified:** If a reservation expires and releases `reserved_quantity`, a late `SUCCESS` callback from SkyPay would fail `CHECK (reserved_quantity >= 0)` or oversell if it blindly decremented `reserved_quantity`.
- **Final Decision:** Inside the locked confirmation transaction, inspect `reservations.status`. If `EXPIRED`, do not touch `reserved_quantity`; check whether `sold_quantity + reserved_quantity + qty <= total_quantity` still has unallocated stock. If available, increment `sold_quantity` and fulfill normally; if sold out, save `payments.status = 'SUCCESS'`, set `orders.status = 'REFUND_REQUIRED'`, log `audit_logs`, and notify Admin and Customer.
- **Reason:** Guarantees zero overselling and zero constraint crashes under webhook delays without inventing automated refund APIs.
- **Classification:** Engineering Judgment + Implementation Assumption.

### DEC-12: SkyPay Integration Boundary (`PaymentGateway` Interface & External Dependency)
- **Problem Identified:** Official SkyPay API documentation, endpoints, credentials, and webhook signature format are not present in the repository.
- **Final Decision:** Isolate SkyPay behind `internal/integrations/skypay.PaymentGateway` (`InitiatePayment`, `VerifyPayment`, `VerifyWebhook`) with a `MockSkyPayGateway` for local development/testing, and document the exact 5 SkyPay artifacts needed prior to live integration in Phase 7.
- **Reason:** Avoids inventing undocumented SkyPay protocols while allowing full end-to-end backend/frontend testing of all workflows prior to receiving credentials.
- **Classification:** External Dependency.

### DEC-13: Configurable 10-Minute Reservation Expiration (`RESERVATION_TTL_MINUTES`)
- **Problem Identified:** SRS §4.5 mandates temporary reservations and expiration release but specifies no duration.
- **Final Decision:** Default `RESERVATION_TTL_MINUTES=10` loaded from environment configuration; expired holds swept every 30–60s via PostgreSQL `FOR UPDATE SKIP LOCKED`.
- **Reason:** Standard checkout window that can be adjusted via config without code changes.
- **Classification:** Implementation Assumption.

### DEC-14: Commission Precedence (`EVENT > ORGANIZER > GLOBAL`) & Seeded Global Default
- **Problem Identified:** SRS §4.7 supports platform, organizer, and event rates but does not state conflict precedence or behavior when no global rule exists.
- **Final Decision:** Apply most-specific active rule precedence (`EVENT > ORGANIZER > GLOBAL`), enforce at most one active rule per target via partial unique indexes, and seed a default `GLOBAL` rule (`0.00%` or `DEFAULT_GLOBAL_COMMISSION_RATE`) that cannot be deactivated without replacement.
- **Reason:** Most intuitive industry standard; prevents runtime checkout failures caused by missing global rules.
- **Classification:** Implementation Assumption.

### DEC-15: Entrance QR Check-In Endpoint in Organizer Portal & Attendance Reporting
- **Problem Identified:** Initial Phase 1 excluded entrance scanning while SRS §4.4 requires entrance QR verification and SRS §5 requires an Event Performance Report showing attendance performance.
- **Final Decision:** Include `POST /api/v1/organizer/events/:id/tickets/verify` and an Organizer Angular verification view that validates `qr_payload` HMAC or `ticket_number`, transitions `VALID -> USED`, and sets `checked_in_at` atomically.
- **Reason:** Fully satisfies SRS §§4.4 and 5 without requiring native mobile apps or external scanner hardware.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-16: All 8 SRS Reports, Date Filtering & PDF/Excel Export Libraries
- **Problem Identified:** Initial Phase 1 omitted the 8 named SRS reports, date filters, and PDF/Excel export tooling.
- **Final Decision:** Specify all 8 reports (`organizers`, `events`, `ticket-sales`, `transactions`, `revenue`, `commissions`, `ticket-availability`, `event-performance`) with `from`/`to` date filtering and `format=json|pdf|xlsx` using `maroto`/`fpdf` (PDF) and `excelize/v2` (Excel).
- **Reason:** Directly mandated by SRS §§5 and 7.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-17: Admin User Management & Organizer/Admin Dashboard Endpoints
- **Problem Identified:** SRS §3 (Admin user management) and SRS §§4.8–4.9 (exact dashboard KPIs) lacked FRs and API endpoints.
- **Final Decision:** Add `FR-02` (`GET /admin/users`, `PATCH /admin/users/:id/status`), `FR-14` (`GET /organizer/dashboard`), and `FR-15` (`GET /admin/dashboard`) returning all SRS-mandated counts, payment breakdowns, and summaries.
- **Reason:** Ensures 100% API and functional coverage of SRS §§3, 4.8, and 4.9.
- **Classification:** Original SRS.

### DEC-18: Unapproved Organizers Blocked from Event Creation & Submission
- **Problem Identified:** Initial Phase 1 implied `PENDING` organizers could create draft events and were only blocked from public review submission.
- **Final Decision:** Block `PENDING`/`REJECTED` organizers (`403 Forbidden`) on all event creation, editing, category, and submission endpoints (`BR-01`).
- **Reason:** Aligns directly with SRS §4.2: *"Approved organizers must be able to register and manage events."*
- **Classification:** Original SRS.

### DEC-19: Post-Approval Event Editing Restrictions & Event Suspension Behavior
- **Problem Identified:** SRS does not specify post-approval edit rules or how suspension affects existing reservations/tickets.
- **Final Decision:**
  - *Editing:* `DRAFT` / `CHANGES_REQUESTED` events are freely editable. Once `APPROVED` and sales exist (`sold > 0`), `capacity` and `total_quantity` cannot drop below `sold + reserved`, category prices with sales cannot be changed, and core verified metadata (`name`, `category`, `start_date`, `location`, `capacity`) is locked (organizers may update description/images or add new categories within remaining capacity).
  - *Suspension:* Immediately blocks new purchases, cancels `ACTIVE` unpaid holds/`PENDING` orders (releasing `reserved_quantity`), sets `VALID` tickets to `SUSPENDED`, preserves financial records, and notifies organizer + affected ticket holders.
- **Reason:** Protects buyers, financial history, and admin verification integrity without inventing refund disbursement logic.
- **Classification:** Implementation Assumption.

### DEC-20: Customer Account Required for Checkout (`customer_id NOT NULL`)
- **Problem Identified:** Initial Phase 1 questioned whether customer accounts were mandatory (`D-07`).
- **Final Decision:** Browsing/searching approved events is public; reserving, purchasing, viewing orders, and downloading tickets require an authenticated `CUSTOMER` account (`customer_id NOT NULL`).
- **Reason:** Matches SRS §3 (`Customer` system user role) and protects `/my-tickets` ownership.
- **Classification:** Original SRS.

### DEC-21: Automated Organizer Payouts & Gateway Refunds Excluded from Scope
- **Problem Identified:** Initial Phase 1 questioned whether organizer payouts and refunds were in scope (`D-08`, `D-09`).
- **Final Decision:** Exclude automated organizer payouts and automated gateway refunds; the platform accurately calculates net organizer earnings in `commission_records` / reports and flags `REFUND_REQUIRED` orders for administrative handling.
- **Reason:** Neither automated payouts nor refund rules appear in the SRS; conservative boundary avoids inventing unsupported financial disbursement logic.
- **Classification:** Implementation Assumption.

### DEC-22: Configurable Single Platform Currency (`DEFAULT_CURRENCY=ETB`)
- **Problem Identified:** SRS does not specify currency; `payments` originally lacked a `currency` column.
- **Final Decision:** Store `currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$')` consistently across `ticket_categories`, `orders`, `payments`, and `commission_records` (plus all API/report/SkyPay DTOs), defaulting to configurable `DEFAULT_CURRENCY=ETB` (`[Assumption]`).
- **Reason:** Guarantees consistent SkyPay amount/currency verification and valid report aggregations without `CHAR(3)` padding quirks or hardcoding currency permanently in SQL.
- **Classification:** Implementation Assumption.

### DEC-23: Token Lifecycle (In-Memory JWT + `HttpOnly` Refresh Cookie) & XSS/CSRF/HTTPS
- **Problem Identified:** Refresh-token transport and XSS/CSRF/HTTPS protections were missing or unspecified.
- **Final Decision:** Store short-lived JWT access token (`15m`) in Angular memory; transport 32-byte random refresh token (`7d`, hashed in `refresh_tokens`, rotated on use) in `HttpOnly; Secure; SameSite=Lax` cookie with `Origin` verification; enforce security headers (CSP, HSTS, `nosniff`) and production HTTPS.
- **Reason:** Protects against both XSS token exfiltration and CSRF attacks per SRS §6.1.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-24: Upload Validation (Magic Bytes, Size Caps) & Private Local File Storage
- **Problem Identified:** Exact file validation and storage mechanics were unspecified.
- **Final Decision:** Enforce magic-byte + extension checks (`PDF/JPEG/PNG` <= 10 MB for legal docs; `JPEG/PNG/WEBP` <= 5 MB for images, max 5 images/event) behind a `StorageService` interface storing files outside webroot (`UPLOAD_DIR`). Legal docs stream only through authenticated owner/admin endpoints with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Reason:** Satisfies SRS §6.1 upload security while keeping deployment self-contained for a student/internship project.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-25: Global Lock Hierarchy & Graceful Sweeper Shutdown
- **Problem Identified:** Multiple concurrent transactions (`TX1`, `TX2`, `TX3`, expiration sweeper, event suspension) touch overlapping tables (`events`, `orders`, `payments`, `reservations`, `ticket_categories`) and risk deadlocks if lock ordering diverges.
- **Final Decision:** Enforce a strict canonical lock acquisition hierarchy (`events` -> `orders` -> `payments` -> `reservations` -> `ticket_categories` ordered by `id ASC`) across all transactions, acquire `SELECT capacity FROM events ... FOR UPDATE` inside the `enforce_event_capacity` trigger, and run the expiration sweeper via `time.NewTicker` + `context.Context` + `sync.WaitGroup` graceful shutdown.
- **Reason:** Eliminates transaction deadlocks, prevents trigger race conditions under `READ COMMITTED`, and ensures clean shutdown without goroutine leaks.
- **Classification:** Engineering Judgment.

### DEC-26: Single Pending Payment Per Order, Scoped Idempotency & `orders.status = 'EXPIRED'`
- **Problem Identified:** When a reservation expired after checkout, `orders.status` had no `EXPIRED` state, `POST /payments` did not explicitly reject expired reservations or concurrent pending payments, and `TX2` needed deterministic handling for late webhooks on expired orders.
- **Final Decision:** Add `'EXPIRED'` to `orders.status`, have the expiry sweeper transition linked `PENDING` orders to `EXPIRED`, require `reservations.status = 'ACTIVE' AND expires_at > NOW()` in `POST /payments`, enforce `uq_payments_one_pending_per_order`, and allow `TX2` late-webhook recovery on `PENDING` or `EXPIRED` orders when stock remains (or `REFUND_REQUIRED` if sold out).
- **Reason:** Closes checkout-expiry race windows and prevents double-charge browser-tab bugs.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-27: Repository Interfaces, Resource Delete/Detail APIs & PostgreSQL FK Indexing
- **Problem Identified:** Skills-based final review identified missing repository interface boundaries for unit testing, missing CRUD endpoints for draft documents/images/categories and single-ticket detail view, missing FK/query indexes in §13.3 (`users`, `organizer_profiles`, documents, images, items, commissions), and missing HTTP server timeouts/bcrypt 72-byte/JWT `alg` pinning details.
- **Final Decision:** Require Go repository interfaces injected into services for unit testability; add `DELETE` endpoints for draft documents/images/categories, `PATCH .../primary`, and `GET /my-tickets/:id`; add all missing FK/query indexes and remove the duplicate `qr_token_hash` index; and enforce `http.Server` timeouts, `http.MaxBytesReader`, `bcrypt` 72-byte length guard, `jwt.WithValidMethods(["HS256"])`, and `go test -race ./...`.
- **Reason:** Aligns the Phase 1 baseline with Clean Architecture, Go, PostgreSQL, REST API, Security, Angular, and QA skills before Phase 2 starts.
- **Classification:** Engineering Judgment.

### DEC-28: Suspended Event Late-Payment Guard & Selective Ticket Reinstatement
- **Problem Identified:** `TX2` previously checked only `reservation.status` and unallocated stock without locking `events` or verifying `events.status == 'APPROVED'`, risking issuing `VALID` tickets for a `SUSPENDED` event. Moreover, event reinstatement (`SUSPENDED -> APPROVED`) lacked explicit filtering to prevent restoring `USED`, `CANCELLED`, or refunded tickets.
- **Final Decision:** Lock `events` first in `TX2`; if `events.status != 'APPROVED'`, prohibit ticket/commission issuance, save `payments.status = 'SUCCESS'`, set `orders.status = 'REFUND_REQUIRED'` (cancelling any `ACTIVE` hold), log audit, and notify Admin + Customer. On event reinstatement (`SUSPENDED -> APPROVED`), restore `SUSPENDED -> VALID` **only** for tickets whose parent `orders.status = 'CONFIRMED'` (never `USED`, `CANCELLED`, or `REFUNDED`). Permanent event cancellation (`CANCELLED`) is not in the SRS and is tracked as an `[Open-Question]`.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-29: Refresh Token `family_id` Reuse Detection & Immediate User Deactivation (`token_version`)
- **Problem Identified:** `refresh_tokens` lacked `family_id`/`parent_token_id`/`used_at`/`revoke_reason` for reuse detection, and stateless 15-minute JWTs allowed deactivated users continued API access until expiry.
- **Final Decision:** Add `family_id`, `parent_token_id`, `used_at`, and `revoke_reason` to `refresh_tokens`; replay of any rotated token revokes the entire `family_id` and writes `audit_logs` (Angular serializes concurrent 401 refreshes into a single request). Add `users.token_version` (`tv` JWT claim) checked by `JWTAuth` via lightweight PK lookup (`is_active = TRUE AND token_version = claims.tv`) so deactivation takes effect immediately across all existing JWTs without Redis.
- **Classification:** Original SRS + Engineering Judgment.

### DEC-30: SkyPay Ambiguous Initiation (`INITIATING` / `INITIATION_UNKNOWN`) & `POST /payments/:id/verify`
- **Problem Identified:** Network timeouts during SkyPay payment initiation left ambiguous state (falsely marking `FAILED` would lose track of sessions created at SkyPay), and `GET /payments/:id/verify` violated HTTP GET safety semantics by mutating order/ticket state.
- **Final Decision:** Persist `payments` as `INITIATING` before calling SkyPay; transition to `PENDING` on 2xx, `FAILED` on deterministic 4xx, or `INITIATION_UNKNOWN` on network timeout/ambiguous failure (preserving hold until reconciled or expired). Separate read-only `GET /payments/:id` from state-changing `POST /payments/:id/verify`.
- **Classification:** External Dependency + Engineering Judgment.

### DEC-31: Ticket Category Soft Deactivation (`is_active`) vs. Historical-Ref-Free Physical Delete
- **Problem Identified:** `DELETE` previously checked only `sold=0, reserved=0`, which would fail with FK violation `23503` if expired/cancelled `reservation_items` or `order_items` referenced the category, and `total_quantity > 0` prevented reclaiming capacity from deactivated unsold categories.
- **Final Decision:** Allow physical `DELETE` **only** when zero `reservation_items` and `order_items` reference the category; otherwise require soft deactivation (`is_active = FALSE`) via `PATCH`, and relax `total_quantity` constraint to `total_quantity >= 0 AND (is_active = FALSE OR total_quantity > 0)` so inactive unsold categories can release capacity (`0`).
- **Classification:** Original SRS + Engineering Judgment.

### DEC-32: Append-Only `audit_logs` Role/Trigger Protection & Storage Compensation Protocol
- **Problem Identified:** Audit log immutability lacked DB-level enforcement, and `StorageService` lacked compensating cleanup rules when DB transactions and file writes diverge.
- **Final Decision:** Restrict `daftech_app` DB role to `SELECT, INSERT` on `audit_logs` plus a `BEFORE UPDATE OR DELETE` trigger (noting honestly that DBA superusers retain override capability), and enforce compensating `StorageService.Delete` on failed upload transactions, post-commit deletion on metadata removal, and 24h+ orphan cleanup.
- **Classification:** Engineering Judgment.

### DEC-33: Administrative Manual Refund Resolution (`REFUND_REQUIRED -> REFUNDED`) & Open Questions
- **Problem Identified:** No operational workflow existed to close `REFUND_REQUIRED` orders once settled manually outside the system, and the 5 refund lifecycle stages needed explicit separation.
- **Final Decision:** Add `'REFUNDED'` to `orders.status` and `GET /admin/orders` + `POST /admin/orders/:id/resolve-refund` (marking linked tickets `CANCELLED`, preserving payment history, logging `audit_logs`, and notifying customer). Explicitly separate `REQUIRED`, `REQUESTED`, `APPROVED`, `PROCESSED`, and `CONFIRMED` stages; track customer refund request/approval policies, permanent event cancellation, TTL, currency, commission precedence, and post-approval re-approval triggers as `[Open-Question]` items in §19 of the baseline and `PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md`.
- **Classification:** Implementation Assumption + Open Question.
