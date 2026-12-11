# DAFTECH Release Verification & Sign-Off Report

**Target Stack:** Go/Gin (`backend/`, PostgreSQL 16 + GORM, `ETB`) + Angular 18+ (`frontend/`) + Nginx reverse proxy (`docker-compose.yml`)  
**Verification Date:** 2026-12-11  

---

## 1. Executive Verdict

**PASS WITH EXTERNAL GATE (`UR-01` SkyPay Live Cutover & `UR-02`/`UR-05`/`UR-07`/`UR-09` Business Sign-Offs Pending):**

All Stage R1 release blockers, Stage V1 operations/backup runbooks, and Stage V2 containerized E2E & backup/restore verification drills passed against live PostgreSQL, Docker containers, Nginx reverse proxy, and Chromium Playwright tests. Switching `SKYPAY_MODE=mock` to `SKYPAY_MODE=live` remains gated behind external SkyPay credentials and production documentation (`UR-01`).

---

## 2. Stage R1 — Release-Gate Fixes Applied & Verified

1. **Vulnerability Remediation (`backend/go.mod`, `backend/go.sum`):**
   - Upgraded `golang.org/x/net` from `v0.63.0` to `v0.64.0`.
   - Observed `govulncheck ./...` result: **`No vulnerabilities found.`** (exit code `0`).
2. **PostgreSQL UUID Scan Fix (`backend/internal/repositories/notification_repository.go`):**
   - Fixed `MarkReadByID` scanning `user_id` into a GORM model struct (`models.Notification`) rather than a bare `uuid.UUID` byte-array alias, resolving `TestPhase4PostgresRepositories` (`converting driver.Value type string to uint8`).
   - Applied the same explicit text-UUID scan pattern to raw SQL `.Scan` calls in `backend/cmd/api/event_integration_test.go` and `backend/cmd/api/reservation_integration_test.go`.
3. **Phase 5–8 Live PostgreSQL Integration & Concurrency Coverage:**
   - `backend/internal/repositories/phase8_repository_test.go`: fixed order currency `'CONFIRMED'` -> `'ETB'`; added integer minor-unit financial integrity assertions (`gross == commission + net`) across all 8 `GORMReportRepository.RunReport` slugs (`organizers`, `events`, `ticket-sales`, `transactions`, `revenue`, `commissions`, `ticket-availability`, `event-performance`); added `TestCommissionLockRuleTargetConcurrency_PostgreSQL` verifying 6 concurrent rule replacements via `LockRuleTarget` preserve `uq_active_organizer_commission` with zero deadlocks or unique violations.
   - `backend/tests/phase5_to_8_e2e_test.go`: isolated the rolled-back `tx` commission index invariant block before committed fixture seeding on `conn` so `StorageOrphanSweeper` + `FilterExistingKeys` see `event_documents` across connections, with `audit_logs`-safe `t.Cleanup`.
   - `backend/cmd/api/phase8_e2e_integration_test.go`: configured `mockGW.SetSessionOutcome(..., SUCCESS)` prior to webhook callback in `TestPhase8EndpointsAndReportsEndToEnd_PostgreSQL`, and added `TestPhase8CommissionGuardAndSuspendedEventRefund_PostgreSQL` verifying HTTP `409 LAST_ACTIVE_GLOBAL_COMMISSION_RULE`, suspended-event order/ticket cascade (`SUSPENDED` tickets, `409` on premature refund resolution), late webhook `SUCCESS` on a suspended event -> `REFUND_REQUIRED` (zero tickets issued), and `POST /api/v1/admin/orders/:id/resolve-refund` -> `REFUNDED` + `CANCELLED` tickets.
   - Normalized PostgreSQL test database cleanup across `internal/repositories` and `cmd/api` integration helpers (`commission_records`, `commission_rules`, `organizer_profiles`, ..., `DELETE FROM users WHERE id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)`) to respect `DEC-32` append-only `audit_logs`.
4. **Nginx CSP & Compose Profile Alignment (`frontend/nginx.conf`, `docker-compose.yml`):**
   - Added `Content-Security-Policy` header (`default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`) to `frontend/nginx.conf` server and static/HTML location blocks.
   - Enabled `profiles: ["app", "fullstack"]` on `migrate` (`["app", "fullstack", "seed"]`), `api`, and `frontend`, plus the one-shot `seed-admin` service (`profiles: ["seed"]`) in `docker-compose.yml`, keeping fail-closed TLS defaults (`APP_ENV=production`, `COOKIE_SECURE=true`) alongside documented plain-HTTP localhost overrides.

---

## 3. Stage V1 — Operations Documentation Delivered

- Created [deployment-and-backup-runbook.md](file:///home/blart/Documents/Daftech/docs/operations/deployment-and-backup-runbook.md) covering:
  - `docker compose --profile app` startup and `COOKIE_SECURE` TLS vs. HTTP rule
  - Idempotent `seed-admin` bootstrap (`docker compose --profile seed run --rm seed-admin`)
  - `golang-migrate` `up` / `version` / `down 1` procedures under the `daftech` owner role
  - `pg_dump -Fc --no-owner` / `pg_restore --no-owner` backup and restore verification (preserving `daftech_app` `GRANT`/`REVOKE` permissions and `audit_logs` immutability trigger)
  - Zero-downtime `QR_HMAC_SECRETS` key rotation (`v2:<new>,v1:<old>`)
  - Reservation expiry & orphan storage reconciliation sweeper monitoring via `slog` JSON logs
  - `UR-01` SkyPay live cutover checklist and `UR-02`, `UR-05`, `UR-07`, `UR-09` stakeholder sign-off gates
- Updated [README.md](file:///home/blart/Documents/Daftech/README.md) with sequential `-p 1` PostgreSQL test commands, `--profile app` / `--profile seed` quickstart, `./e2e/run-e2e.sh`, and runbook links.

---

## 4. Stage V2 — Observed Verification Gate Results

| Check | Command | Observed Result |
| :--- | :--- | :--- |
| Go formatting & `vet` | `test -z "$(gofmt -l cmd internal)" && go vet ./...` | Exit `0` |
| Go vulnerability scan | `govulncheck ./...` | Exit `0` — `No vulnerabilities found.` |
| Migration lifecycle | `TEST_MIGRATION_LIFECYCLE=1 go test -v -count=1 -run TestMigrationsLifecycle ./tests/` | **PASS** (`0.14s`) |
| Full Go unit + race + live PostgreSQL suite | `go test -v -count=1 -race -p 1 ./...` (against `postgres-test`) | **PASS** — all 15 packages passed (`cmd/api` `20.864s`, `cmd/seed-admin` `16.383s`, `internal/config` `1.029s`, `internal/database` `1.183s`, `internal/dto` `1.024s`, `internal/handlers` `1.121s`, `internal/integrations/skypay` `1.099s`, `internal/integrations/storage` `1.163s`, `internal/jobs` `1.024s`, `internal/middleware` `1.038s`, `internal/models` `1.011s`, `internal/repositories` `1.774s`, `internal/services` `57.674s`, `internal/utils` `12.000s`, `tests` `2.044s`) |
| Angular unit tests & production bundle | `cd frontend && npx ng test --watch=false && npm run build` | **PASS** — `48` test files (`48 passed`), `142` tests (`142 passed`); production build clean (`dist/daftech-frontend`, `0` CommonJS/budget warnings) |
| Docker image builds | `docker build -t daftech-backend:verify ./backend && docker build -t daftech-frontend:verify ./frontend` | Exit `0` (`daftech-backend:verify` & `daftech-frontend:verify`) |
| Ephemeral E2E suite | `./e2e/run-e2e.sh` | **PASS** — `1 passed (22.6s)` |
| Containerized full-stack E2E (`--profile app` + `--profile seed`) | `APP_ENV=development COOKIE_SECURE=false SKYPAY_MODE=mock docker compose -p daftech-verify --profile app up -d --build --wait`, `seed-admin`, `E2E_BASE_URL=http://127.0.0.1:8081 npx playwright test` | **PASS** — `/nginx-health` (`ok`), `/health` (`{"data":{"status":"ok"}}`), `/events` SPA (`200 OK` with `Content-Security-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy`, `Permissions-Policy`), Playwright `1 passed (26.6s)` |
| Containerized API non-root UID & `APP_ENV=production` healthcheck | `docker compose exec -T api id`; `APP_ENV=production COOKIE_SECURE=true ENABLE_SWAGGER=false SKYPAY_MODE=live ... up -d --wait api` | `uid=100(daftech) gid=101(daftech)`; `api` reached `Healthy`, `/health` returned `{"data":{"status":"ok"}}` |
| PostgreSQL `pg_dump -Fc` / `pg_restore` drill | Dump `daftech_dev` -> restore `daftech_restore_verify` (`--no-owner`, preserving privileges) | **PASS** — `schema_migrations` (`version=4`, `dirty=f`), `users=3`, `events=1`, `orders=1`, `tickets=2`, `audit_logs=19`; `UPDATE audit_logs` rejected (`ERROR: audit_logs is append-only`); `daftech_app` `SELECT` succeeded (`19`) and `DELETE FROM audit_logs` denied (`ERROR: permission denied for table audit_logs`) |
