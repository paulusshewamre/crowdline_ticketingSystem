# Requirements Coverage Matrix
## DAFTech Event Ticketing Management System — Final Phase 1 Verification

**Authoritative Business Reference:** [DAFTech_Event_Ticketing_System_Internship_SRS.pdf](file:///home/blart/Documents/Daftech/docs/phase1/DAFTech_Event_Ticketing_System_Internship_SRS.pdf)  
**Initial Draft Reviewed:** `phase-1-requirements-and-architecture.md` *(superseded & removed)*  
**Final Approved Baseline:** [phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-requirements-and-architecture-final.md) *(v4.0 Frozen)*  
**Final Decisions Register:** [phase-1-final-decisions.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-final-decisions.md)  
**Issue Resolution Report:** [PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md](file:///home/blart/Documents/Daftech/docs/phase1/PHASE1_FINAL_REVIEW_AND_ISSUE_RESOLUTION.md)  
**Technology Stack Note:** Per project mandate, the backend is intentionally changed from ASP.NET Core 9 / C# / Entity Framework Core to **Golang**, while retaining **Angular** and **PostgreSQL**. This technology change is final and valid.

---

## Summary Counts

| Status | Initial Draft | Final Phase 1 Baseline |
|---|---:|---:|
| Covered | 28 | **61** |
| Covered (External Spec Pending — Isolated via `PaymentGateway`) | 0 | **4** (`SRS-4.4.4`, `SRS-4.6.1`–`4.6.3`) |
| Partially Covered | 19 | **0** |
| Missing | 13 | **0** |
| Incorrect | 3 | **0** |
| Requires Clarification | 2 | **0** *(resolved via `DEC-03`, `DEC-14`)* |
| **Total Tracked SRS Requirements** | **65** | **65** |

---

## Requirements Coverage Matrix

| Requirement ID | Original SRS Requirement | Initial Draft Status | Final Phase 1 Status | Final Baseline Reference (`phase-1-requirements-and-architecture-final.md`) |
|---|---|---|---|---|
| **SRS-3.1** | System Administrator role: manage users, approve organizers and events, configure commissions, monitor entire system (SRS §3) | Partially Covered | **Covered** | §3.1, §3.2, `FR-02`, `FR-04`, `FR-06`, `FR-13`, `FR-15`, `FR-17`, `FR-18`, §15.1–§15.5 (`DEC-17`) |
| **SRS-3.2** | Event Organizer role: register events, upload legal documents, manage ticket categories, monitor sales, view financial reports (SRS §3) | Covered | **Covered** | §3.1, §3.2, `FR-03`, `FR-05`, `FR-06`, `FR-14`, `FR-17`, §15.2–§15.5 |
| **SRS-3.3** | Customer role: browse events, purchase tickets, make payments, access purchased tickets (SRS §3) | Covered | **Covered** | §3.1, §3.2, `FR-07`, `FR-09`–`FR-12`, §15.4 (`DEC-20`) |
| **SRS-4.1.1** | Event organizers can register and provide basic organization and contact information (SRS §4.1) | Covered | **Covered** | `FR-01`, `FR-03`, §13.2 (`organizer_profiles` `NOT NULL` contact fields + `updated_at`), §15.2 |
| **SRS-4.1.2** | Administrator reviews and approves or rejects organizer registrations (SRS §4.1) | Covered | **Covered** | `FR-04`, §7.1, §15.2 (`approve` & `reject` endpoints) |
| **SRS-4.1.3** | Only approved organizers can publish events; approved organizers register and manage events (SRS §4.1, §4.2) | Partially Covered | **Covered** | §3.2, `FR-05`, `BR-01`, §15.3 (`ORGANIZER*` requires `APPROVED` status; `DEC-18`) |
| **SRS-4.1.4** | Organizer receives a notification about organizer approval status (SRS §4.1) | Covered | **Covered** | `FR-04`, `FR-16`, §7.1, §13.2 (`notifications`), §15.5 |
| **SRS-4.2.1** | Approved organizers can register and manage events (SRS §4.2) | Covered | **Covered** | `FR-05`, `BR-01`, §15.3 (including edit/delete rules; `DEC-18`, `DEC-19`) |
| **SRS-4.2.2** | Event form must include: Event Name, Event Category (Concert, Festival, Exhibition, Sports, Conference, others), Description, Event Date (start date/time), Location, Total Attendance Capacity | Incorrect | **Covered** | `FR-05`, §13.2 (`events`: `description NOT NULL`, `start_date NOT NULL`, `end_date NULL`, category `CHECK`; `DEC-04`) |
| **SRS-4.2.3** | Event form must include Ticket Categories (Normal, VIP, VVIP, others), Ticket Package (description & benefits), Ticket Price, Ticket Quantity (SRS §4.2) | Partially Covered | **Covered** | `FR-05`, §13.2 (`ticket_categories`: `description NOT NULL`, `updated_at`), §15.3 (`POST`/`PATCH`/`DELETE`) |
| **SRS-4.2.4** | Event form must include Legal Documents (required permits/supporting docs) and Event Image (promotional images) (SRS §4.2) | Covered | **Covered** | `FR-05`, §13.2 (`event_documents`, `event_images` with `file_size`, `mime_type NOT NULL`, single primary index), §15.3, §16 (`DEC-24`) |
| **SRS-4.3.1** | Organizer submits the event for administrative review (SRS §4.3) | Covered | **Covered** | `FR-06`, §7.2, §15.3 (`POST /events/:id/submit`) |
| **SRS-4.3.2** | Administrator reviews event information and uploaded legal documents (SRS §4.3) | Covered | **Covered** | `FR-06`, §15.3 (`GET /admin/events/:id`, `GET /events/:id/documents/:docId`) |
| **SRS-4.3.3** | Administrator can approve, reject, or request corrections for submitted events (SRS §4.3) | Covered | **Covered** | `FR-06`, §7.2, §13.2 (`events.reviewed_at`, `review_comments`), §15.3 (`approve`, `reject`, `request-changes`) |
| **SRS-4.3.4** | Organizer receives the event approval status notification (SRS §4.3) | Missing | **Covered** | `FR-06`, `FR-16`, §7.2 (every admin transition notifies organizer) |
| **SRS-4.3.5** | Only approved events become publicly available for ticket sales (SRS §4.3) | Requires Clarification | **Covered** | `FR-06`, `FR-07`, `BR-02`, §7.2, §13.2 (single `events.status` lifecycle; `DEC-03`) |
| **SRS-4.3.6** | Administrator must be able to suspend an event when necessary (SRS §4.3) | Partially Covered | **Covered** | `FR-06`, §7.2, §7.4, §13.2 (`suspended_by`, `suspended_at`, `suspension_reason`), §15.3 (`suspend`/`unsuspend`; `DEC-19`, `DEC-28`) |
| **SRS-4.4.1** | Customers browse approved & published events; search and filter by category, date, and location (SRS §4.4) | Partially Covered | **Covered** | `FR-07`, §13.3 (`events` indexes), §15.3 (`GET /events?q=&category=&date_from=&date_to=&location=&page=&limit=`) |
| **SRS-4.4.2** | Customers view event information and available ticket categories (SRS §4.4) | Covered | **Covered** | `FR-07`, §15.3 (`GET /events/:id`, `GET /events/:id/ticket-categories`) |
| **SRS-4.4.3** | Customers select ticket category and quantity and review total payment amount (SRS §4.4) | Covered | **Covered** | `FR-09`, `FR-10`, §7.3, §15.4 (server-side total calculation & `unit_price` snapshot) |
| **SRS-4.4.4** | Customers complete payment through SkyPay (SRS §4.4) | Covered | **Covered (External Spec Pending)** | `FR-11`, §15.4, §18.1 (`PaymentGateway` interface + `MockSkyPayGateway`; live SkyPay docs tracked in `UR-01`, `DEC-12`) |
| **SRS-4.4.5** | Customers receive electronic tickets after successful payment (SRS §4.4) | Covered | **Covered** | `FR-11`, `FR-12`, §7.3, §13.2 (`tickets`) |
| **SRS-4.4.6** | Customers view and download purchased tickets (SRS §4.4) | Missing | **Covered** | `FR-12`, §10, §15.4 (`GET /my-tickets`, `GET /my-tickets/:id`, `GET /my-tickets/:id/download` PDF) |
| **SRS-4.4.7** | Each electronic ticket has a unique ticket number and QR code for verification at the event entrance (SRS §4.4) | Incorrect | **Covered** | `FR-12`, `BR-10`, §13.2 (`qr_payload` + `qr_token_hash`), §15.4 (`POST /organizer/events/:id/tickets/verify`; `DEC-07`, `DEC-15`) |
| **SRS-4.5.1** | Calculate available tickets for each ticket category (SRS §4.5) | Covered | **Covered** | `FR-08`, §13.2 (`ticket_categories`), §15.3 |
| **SRS-4.5.2** | Reduce available ticket quantities after successful payment (SRS §4.5) | Covered | **Covered** | `FR-08`, `FR-11`, §7.3 (`TX2`) |
| **SRS-4.5.3** | Prevent purchases exceeding available quantity or approved event capacity (SRS §4.5) | Incorrect | **Covered** | `FR-05`, `FR-08`, `BR-03`, §13.2, §13.3 (`events` `FOR UPDATE` + `enforce_event_capacity` trigger; `DEC-06`) |
| **SRS-4.5.4** | Temporarily reserve tickets during the payment process (SRS §4.5) | Covered | **Covered** | `FR-09`, `BR-04`, §13.2 (`reservations`), §15.4 (`DEC-13`) |
| **SRS-4.5.5** | Release reserved tickets when payment fails or expires (SRS §4.5) | Partially Covered | **Covered** | `FR-09`, `FR-11`, `BR-04`, `BR-07`, §7.3 (`TX3` immediate release + `SKIP LOCKED` expiry sweeper + late-callback safety; `DEC-10`, `DEC-11`, `DEC-26`) |
| **SRS-4.5.6** | Prevent duplicate ticket issuance for the same transaction (SRS §4.5) | Partially Covered | **Covered** | `FR-11`, `FR-12`, `BR-06`, §13.2 (`tickets` `UNIQUE (order_item_id, ticket_sequence)`), §13.3 (`uq_payments_one_success_per_order`) |
| **SRS-4.6.1** | Initiate payment requests through SkyPay and generate payment references (SRS §4.6) | Partially Covered | **Covered (External Spec Pending)** | `FR-11`, §13.2 (`payments.payment_reference`, `currency`), §15.4, §18.1 (`UR-01`, `DEC-09`, `DEC-12`) |
| **SRS-4.6.2** | Receive payment confirmation through secure callbacks or webhooks (SRS §4.6) | Partially Covered | **Covered (External Spec Pending)** | `FR-11`, §15.4 (`POST /payments/skypay/callback`), §16, §18.1 (`UR-01`, `DEC-12`) |
| **SRS-4.6.3** | Verify payment status with the SkyPay backend (SRS §4.6) | Covered | **Covered (External Spec Pending)** | `FR-11`, `BR-05`, §7.3, §15.4 (`POST /payments/:id/verify` + `GET /payments/:id`), §18.1 (`UR-01`, `DEC-12`, `DEC-30`) |
| **SRS-4.6.4** | Automatically confirm ticket purchases after successful payment (SRS §4.6) | Covered | **Covered** | `FR-11`, §7.3 (`TX2` + `events.status` guard), §9.2 (`TransactionManager`; `DEC-28`) |
| **SRS-4.6.5** | Handle failed, pending, cancelled, and successful transactions (SRS §4.6) | Partially Covered | **Covered** | `FR-11`, §7.3–§7.4, §13.2 (`payments.status` incl. `INITIATING`/`INITIATION_UNKNOWN`, `orders.status` incl. `EXPIRED`, `REFUND_REQUIRED`, `REFUNDED`; `DEC-10`, `DEC-26`, `DEC-30`, `DEC-33`) |
| **SRS-4.6.6** | Maintain transaction history and prevent duplicate payment processing (SRS §4.6) | Partially Covered | **Covered** | `FR-11`, `BR-06`, §13.2 (`failure_reason`, `raw_provider_payload`, `UNIQUE (order_id, idempotency_key)`), §13.3 (`uq_payments_provider_ref`, `uq_payments_one_pending_per_order`, `uq_payments_one_success_per_order`; `DEC-09`, `DEC-26`, `DEC-30`) |
| **SRS-4.6.7** | Ticket issuance must depend on verified payment confirmation, not customer browser response (SRS §4.6) | Covered | **Covered** | `FR-11`, `BR-05`, §7.3, §16 |
| **SRS-4.7.1** | Administrator configures platform commission percentage (SRS §4.7) | Covered | **Covered** | `FR-13`, §13.2 (`commission_rules` `GLOBAL`), §15.5 (seeded global default; `DEC-14`) |
| **SRS-4.7.2** | Commission rates configurable for individual organizers or events (SRS §4.7) | Requires Clarification | **Covered** | `FR-13`, `BR-09`, §13.2 (`CHECK` scope integrity), §13.3 (partial unique active-rule indexes), §15.5 (`DEC-14`) |
| **SRS-4.7.3** | System calculates commission for every successful transaction (SRS §4.7) | Partially Covered | **Covered** | `FR-13`, §13.2 (`orders` premature commission fields removed; `commission_records` created on verified payment; `DEC-08`) |
| **SRS-4.7.4** | Organizers view gross sales, commission deductions, and net revenue (SRS §4.7) | Covered | **Covered** | `FR-14`, `FR-17`, §15.5 |
| **SRS-4.7.5** | Administrators monitor total platform commissions and organizer earnings (SRS §4.7) | Covered | **Covered** | `FR-15`, `FR-17`, §15.5 |
| **SRS-4.7.6** | Commission calculations recorded for auditing and financial reporting (SRS §4.7) | Covered | **Covered** | `FR-13`, `FR-18`, `BR-09`, `BR-11`, §13.2 (`commission_records` `ON DELETE RESTRICT`) |
| **SRS-4.8.1** | Organizer Dashboard: registered/approved/pending events, sold/available tickets, successful transactions/sales revenue, commission deductions/net revenue, sales by category, transaction history, event performance reports (SRS §4.8) | Partially Covered | **Covered** | `FR-14`, §10, §15.5 (`GET /organizer/dashboard`, `GET /organizer/reports/*`; `DEC-17`) |
| **SRS-4.8.2** | Organizers access only their own events, tickets, and financial information (SRS §4.8) | Covered | **Covered** | §3.2, `BR-08`, `FR-14`, `FR-17`, §16 |
| **SRS-4.9.1** | Admin Dashboard: registered & pending organizers; registered, pending, approved, rejected events; total customers & tickets sold; successful/failed payments & volume; total commission & event/organizer performance summaries (SRS §4.9) | Partially Covered | **Covered** | `FR-15`, §10, §15.5 (`GET /admin/dashboard`; `DEC-17`) |
| **SRS-5.1** | Organizer Report: organizer registration and activity information (SRS §5) | Missing | **Covered** | `FR-17` (#1), §15.5 (`GET /admin/reports/organizers`; `DEC-16`) |
| **SRS-5.2** | Event Report: event registration, approval, and status (SRS §5) | Missing | **Covered** | `FR-17` (#2), §15.5 (`GET /*/reports/events`; `DEC-16`) |
| **SRS-5.3** | Ticket Sales Report: tickets sold by event and category (SRS §5) | Missing | **Covered** | `FR-17` (#3), §15.5 (`GET /*/reports/ticket-sales`; `DEC-16`) |
| **SRS-5.4** | Transaction Report: successful, failed, pending, and cancelled payments (SRS §5) | Missing | **Covered** | `FR-17` (#4), §15.5 (`GET /*/reports/transactions`; `DEC-16`) |
| **SRS-5.5** | Revenue Report: gross revenue and net organizer revenue (SRS §5) | Missing | **Covered** | `FR-17` (#5), §15.5 (`GET /*/reports/revenue`; `DEC-16`) |
| **SRS-5.6** | Commission Report: platform and organizer commission calculations (SRS §5) | Missing | **Covered** | `FR-17` (#6), §15.5 (`GET /*/reports/commissions`; `DEC-16`) |
| **SRS-5.7** | Ticket Availability Report: total, sold, reserved, and available tickets (SRS §5) | Missing | **Covered** | `FR-17` (#7), §15.5 (`GET /*/reports/ticket-availability`; `DEC-16`) |
| **SRS-5.8** | Event Performance Report: sales and attendance performance by event (SRS §5) | Missing | **Covered** | `FR-17` (#8), `FR-12`, §15.5 (`GET /*/reports/event-performance`; `DEC-15`, `DEC-16`) |
| **SRS-5.9** | Reports must support date filtering (SRS §5) | Missing | **Covered** | `FR-17`, §15.5 (`from` & `to` query parameters across all 8 reports) |
| **SRS-5.10** | Reports must support export to PDF and Excel (SRS §5, §7) | Missing | **Covered** | `FR-17`, §10, §11 (`maroto`/`fpdf`, `excelize/v2`), §15.5 (`format=json\|pdf\|xlsx`) |
| **SRS-6.1.1** | RBAC authentication, strong password hashing, JWT token management, backend input validation (SRS §6.1) | Covered | **Covered** | `FR-01`, `FR-02`, §5, §9.4, §13.2 (`users.token_version`, `refresh_tokens.family_id`), §16 (`bcrypt`, `HS256` pinning, `HttpOnly` refresh rotation + reuse revocation, `go-playground/validator`; `DEC-23`, `DEC-29`) |
| **SRS-6.1.2** | Protect against SQL injection, XSS, CSRF, and other common vulnerabilities (SRS §6.1) | Partially Covered | **Covered** | §5, §9.4, §16 (parameterized SQL, CSP, Angular sanitization, `SameSite=Lax` + `Origin` check, `http.MaxBytesReader`, timeouts) |
| **SRS-6.1.3** | Use HTTPS for all production communications (SRS §6.1) | Missing | **Covered** | §5, §16 (mandatory production TLS + HSTS) |
| **SRS-6.1.4** | Secure API endpoints, payment credentials, SkyPay callback validation, server-side verification, audit logs, organizer isolation (SRS §6.1) | Covered | **Covered** | `FR-11`, `FR-18`, §5, §13.3 (`audit_logs` append-only trigger & `daftech_app` role), §16, §18.1 (`DEC-32`) |
| **SRS-6.1.5** | Secure document/image uploads and rate limiting for sensitive endpoints (SRS §6.1) | Partially Covered | **Covered** | `FR-03`, `FR-05`, §9.4, §16, §18.2 (magic-byte checks, size caps, private webroot, `Content-Disposition`, rate-limit targets; `DEC-24`) |
| **SRS-6.2.1** | Fast response times, query optimization, DB indexes, pagination, Angular loading optimization (SRS §6.2) | Partially Covered | **Covered** | §5, §9.3, §10, §13.3 (complete FK/query/partial indexes, standard pagination envelope, Angular lazy routes) |
| **SRS-6.2.2** | Prevent duplicate ticket sales during simultaneous purchases; DB transactions for payment & inventory (SRS §6.2) | Covered | **Covered** | §5, §9.2 (`TransactionManager`), §9.1 (global lock hierarchy), §13.3, §17 (`go test -race` + 50-goroutine gate; `DEC-02`, `DEC-06`, `DEC-25`) |
| **SRS-6.3.1** | Reliability & Data Integrity: accurate inventory/financials, prevent duplicate transactions/tickets, error handling/logging, backup/recovery, payment-ticket consistency (SRS §6.3) | Partially Covered | **Covered** | §5, §9.3–§9.5 (`slog`, standard errors, graceful shutdown), §13.2–§13.3 (`ON DELETE RESTRICT`, partial unique indexes), §20 (backup runbook) |
| **SRS-7.1** | Technology Stack & Deliverables: Angular, PostgreSQL, SkyPay, Swagger/OpenAPI, Git, ER diagram, testing & deployment docs (SRS §7, §8; Backend intentionally changed to Go) | Partially Covered | **Covered** | §11 (`Go` + `Angular` + `PostgreSQL` + `swaggo` + `maroto`/`fpdf` + `excelize` + `Git`), §14 (ER diagram), §17, §20 (`DEC-01`) |
