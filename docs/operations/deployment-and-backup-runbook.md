# Crowdline Operations, Deployment, Backup & Cutover Runbook

Authoritative baseline references:
- [phase-1-requirements-and-architecture-final.md](../phase1/phase-1-requirements-and-architecture-final.md) (§5, §13.3, §§18–20)
- [docker-compose.yml](../../docker-compose.yml)
- [backend/.env.example](../../backend/.env.example)

---

## 1. Containerized Deployment (`docker compose --profile app`)

### 1.1 Production Configuration Requirements
When running `api` with `APP_ENV=production` (the fail-closed default in [config.go](../../backend/internal/config/config.go)):
- `JWT_SECRET`: random secret >= 32 characters (never commit real secrets or reuse local defaults).
- `QR_HMAC_SECRETS`: comma-separated versioned HMAC keys (`v1:<secret>`, minimum 16-char secret per version).
- `COOKIE_SECURE=true` and `ENABLE_SWAGGER=false` (enforced by production config validation).
- `CORS_ALLOWED_ORIGINS`: exact HTTPS origin(s), e.g., `https://tickets.crowdline.et`.
- `SKYPAY_MODE=live`, valid HTTPS `SKYPAY_BASE_URL` (without query/fragment), `SKYPAY_MERCHANT_ID`, `SKYPAY_API_KEY`, and `SKYPAY_CALLBACK_SECRET` (also enforced in `APP_ENV=production`).
- `DATABASE_URL`: connects as least-privilege runtime role `crowdline_app` (never as the `crowdline` migration/DDL owner).

> [!IMPORTANT]
> **HTTP vs. TLS Cookie Rule (`COOKIE_SECURE`):** In production behind TLS termination, keep `APP_ENV=production` and `COOKIE_SECURE=true` so browsers only send `HttpOnly` refresh cookies over HTTPS. For local plain-HTTP evaluation or containerized Playwright E2E against `http://127.0.0.1:8081` without TLS, explicitly override `APP_ENV=development COOKIE_SECURE=false SKYPAY_MODE=mock`; otherwise plain-HTTP user agents reject `Secure` refresh cookies and `/api/v1/auth/refresh` will not persist a session.

### 1.2 Startup Sequence
1. Ensure required environment variables are exported (e.g., via shell or untracked `.env` consumed by Docker Compose).
2. Build images and start the full stack (`postgres`, `migrate`, `api`, `frontend`):
   ```bash
   docker compose --profile app up -d --build
   ```
3. Verify container health and reverse-proxy routing:
   ```bash
   docker compose --profile app ps
   curl -fsS http://127.0.0.1:${FRONTEND_PORT:-8081}/nginx-health
   curl -fsS http://127.0.0.1:${FRONTEND_PORT:-8081}/health
   curl -fsSI http://127.0.0.1:${FRONTEND_PORT:-8081}/ | grep -iE 'content-security-policy|x-frame-options|x-content-type-options'
   ```
   Expected security headers on `frontend` responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`, and `Content-Security-Policy` (`frame-ancestors 'none'`).

### 1.3 Initial Admin Bootstrap (`seed-admin`)
Run the one-shot bootstrap CLI (`cmd/seed-admin`) after `migrate` reaches head:
```bash
SEED_ADMIN_EMAIL="admin@crowdline.et" \
SEED_ADMIN_PASSWORD="replace-with-strong-admin-password" \
SEED_ADMIN_FULL_NAME="Crowdline System Admin" \
docker compose --profile seed run --rm seed-admin
```
The command is idempotent: if an admin account already exists, it logs `"admin account already exists; skipping"` without overwriting credentials.

---

## 2. Database Migration Lifecycle (`golang-migrate`)

Migrations are owned exclusively by the `crowdline` role and located in `backend/migrations/` (`000001` through `000008`). Never run migrations using `crowdline_app`.

- **Check current migration version:**
  ```bash
  migrate -path backend/migrations \
    -database "postgres://${POSTGRES_USER:-crowdline}:${POSTGRES_PASSWORD}@127.0.0.1:5432/${POSTGRES_DB:-crowdline_dev}?sslmode=disable" \
    version
  ```
- **Apply all pending migrations (`up`):**
  ```bash
  migrate -path backend/migrations \
    -database "postgres://${POSTGRES_USER:-crowdline}:${POSTGRES_PASSWORD}@127.0.0.1:5432/${POSTGRES_DB:-crowdline_dev}?sslmode=disable" \
    up
  ```
- **Roll back a single failed release step (`down 1`) — take a pre-migration `pg_dump` first:**
  ```bash
  migrate -path backend/migrations \
    -database "postgres://${POSTGRES_USER:-crowdline}:${POSTGRES_PASSWORD}@127.0.0.1:5432/${POSTGRES_DB:-crowdline_dev}?sslmode=disable" \
    down 1
  ```

---

## 3. PostgreSQL & Upload Volume Backup / Restore Drill (`pg_dump -Fc` / `pg_restore`)

### 3.1 Taking Backups
Create both a custom-format PostgreSQL archive (`-Fc`) and an archive of the persistent `crowdline_uploads` volume (`/app/uploads`):
```bash
mkdir -p backups
TS="$(date -u +%Y%m%dT%H%M%SZ)"

# 1. Logical PostgreSQL custom-format dump (includes schema, data, triggers, functions, and crowdline_app grants)
docker compose exec -T postgres pg_dump \
  -U "${POSTGRES_USER:-crowdline}" \
  -d "${POSTGRES_DB:-crowdline_dev}" \
  -Fc --no-owner \
  > "backups/crowdline_db_${TS}.dump"

# 2. Persistent uploaded documents/images archive
docker run --rm \
  -v crowdline_uploads:/uploads:ro \
  -v "$(pwd)/backups:/backup" \
  alpine:3.21 tar -czf "/backup/crowdline_uploads_${TS}.tar.gz" -C /uploads .
```

### 3.2 Restore & `crowdline_app` Least-Privilege Verification Drill
Test restores into an isolated target database (never overwrite live production before verifying the restore):
```bash
# Restore into an isolated verification DB (preserving crowdline_app GRANT/REVOKE privileges)
docker compose exec -T postgres-test dropdb -U crowdline_test --if-exists crowdline_restore_verify
docker compose exec -T postgres-test createdb -U crowdline_test crowdline_restore_verify
docker compose exec -T postgres-test pg_restore \
  -U crowdline_test -d crowdline_restore_verify \
  --clean --if-exists --no-owner \
  < "backups/crowdline_db_${TS}.dump"
```
*(If transferring across clusters where role names differ and `--no-privileges` is passed, re-apply `backend/migrations/000004_permissions.up.sql` and `CONNECT` grant for `crowdline_app` immediately after `pg_restore`.)*
Verify critical post-restore invariants:
1. Check `schema_migrations` version and row counts across `users`, `events`, `orders`, `payments`, `tickets`, `commission_records`, and `audit_logs`.
2. Re-verify `audit_logs` append-only immutability (`DEC-32`):
   - `UPDATE audit_logs SET action = 'TAMPERED'` and `DELETE FROM audit_logs` must fail with `audit_logs is append-only`.
3. Re-verify `crowdline_app` role grants (`000004_permissions`): ensure `crowdline_app` has `LOGIN`, zero DDL rights, and only `SELECT, INSERT` (never `UPDATE`/`DELETE`) on `audit_logs`.

---

## 4. Zero-Downtime `QR_HMAC_SECRETS` Key Rotation (`DEC-29`)

Tickets store `v1.<ticket_number>.<base64url_hmac>` payloads ([qr.go](../../backend/internal/utils/qr.go)). `utils.NewQRSigner` uses the **first** listed key to sign newly issued tickets and accepts **all** listed keys when verifying scanned QR payloads at venue entrance check-in.

1. Generate a new cryptographically random key (`openssl rand -hex 32`) assigned to the next version prefix (e.g., `v2`).
2. Update `QR_HMAC_SECRETS` with the new key **prepended** while keeping existing active keys:
   ```bash
   QR_HMAC_SECRETS="v2:<new-64-hex-secret>,v1:<previous-secret>"
   ```
3. Perform a rolling restart/recreate of `api`:
   ```bash
   docker compose --profile app up -d --no-deps api
   ```
4. Verify:
   - Newly purchased tickets carry `v2.` QR payloads.
   - Pre-rotation `v1.` tickets remain valid (`POST /api/v1/organizer/tickets/check-in`) with zero disruption.
5. **Key retirement:** Remove `v1:<previous-secret>` only after every event carrying `v1.` tickets has concluded or been archived.

---

## 5. Background Sweepers & `slog` Monitoring

The `api` binary runs two coordinated background workers started in [main.go](../../backend/cmd/api/main.go) with graceful `Stop()` / `Wait()` draining on `SIGINT`/`SIGTERM`:

| Worker | Configuration | Behavior & `slog` Signals |
| :--- | :--- | :--- |
| **Reservation Expiry Sweeper** (`internal/jobs/reservation_expiry_sweeper.go`) | `RESERVATION_TTL_MINUTES` (default `10`), `RESERVATION_SWEEPER_INTERVAL_SECONDS` (default `30`) | Releases expired `ACTIVE` holds cleanly. Logs `"expired overdue ticket reservations"` (`expired_count`) or `"reservation expiry sweep failed"` (`error`). |
| **Orphan Storage Reconciliation Sweeper** (`internal/jobs/storage_orphan_sweeper.go`) | `STORAGE_PROVIDER` (`local` or `r2`), `STORAGE_ORPHAN_SWEEPER_INTERVAL_MINUTES` (default `60`), `STORAGE_ORPHAN_MIN_AGE_HOURS` (default `24`) | Lists keys from the configured storage backend (`UPLOAD_DIR` for `local`, `ListObjectsV2` for `r2`) older than `MinAge`, filters active keys across `organizer_documents`, `event_documents`, and `event_images` in PostgreSQL, and deletes at most 500 unreferenced old objects per pass. Logs `"completed orphaned storage key reconciliation"` (`scanned_count`, `deleted_count`, `failed_count`) or `"storage orphan sweep failed"` (`error`). |

Inspect live structured JSON logs:
```bash
docker compose --profile app logs -f api | grep -E "reconciliation|reservation|shutdown|error"
```
Verify `/app/uploads` disk usage on the `api` container does not grow unbounded due to crashed uploads:
```bash
docker compose exec api du -sh /app/uploads
```

---

## 6. `UR-01` Live SkyPay Cutover & Stakeholder Open-Questions Checklist

Complete all items below before switching `SKYPAY_MODE=mock` to `SKYPAY_MODE=live` in production (see [phase-1-requirements-and-architecture-final.md](../phase1/phase-1-requirements-and-architecture-final.md) §§18–19):

### 6.1 `UR-01` Technical Integration Sign-Off (`internal/integrations/skypay/http_gateway.go`)
- [ ] Official SkyPay sandbox and production HTTPS base URLs received and configured (`SKYPAY_BASE_URL`, no query string or fragment).
- [ ] Production credentials provisioned in untracked secret manager (`SKYPAY_MERCHANT_ID`, `SKYPAY_API_KEY`, `SKYPAY_CALLBACK_SECRET`).
- [ ] Payment initiation endpoint path, request JSON schema (currency `ETB`, idempotency key / merchant reference), and checkout URL redirect host validated in sandbox.
- [ ] Webhook signature header (`X-SkyPay-Signature` / provider spec) and HMAC payload canonicalization verified against live SkyPay sandbox callbacks.
- [ ] Server-to-server `VerifyPayment` lookup by `payment_reference` verified for timeout/`INITIATION_UNKNOWN` recovery flows.
- [ ] End-to-end sandbox smoke test executed: initiate payment -> complete test checkout -> webhook + verify -> `CONFIRMED` order -> QR ticket PDF generated.

### 6.2 Business Policy Open-Questions Sign-Off (`UR-02`, `UR-05`, `UR-07`, `UR-09`)
- [ ] **`UR-02`:** Confirm production `RESERVATION_TTL_MINUTES` (`10` vs. `15` min) and single-currency `DEFAULT_CURRENCY=ETB` policy.
- [ ] **`UR-05`:** Confirm commission precedence (`EVENT > ORGANIZER > GLOBAL`), default `DEFAULT_GLOBAL_COMMISSION_RATE`, and whether future effective-date rule scheduling is required.
- [ ] **`UR-07`:** Confirm policy on post-approval edits (`start_date`, `location`, `capacity`) before first ticket sale (`PENDING_REVIEW` re-approval vs. locked fields).
- [ ] **`UR-09`:** Confirm permanent event cancellation workflow (`SUSPENDED -> CANCELLED`), customer refund request/SLA policy, and manual `POST /api/v1/admin/orders/:id/resolve-refund` operating procedures.

---

## 7. Production Cloud File Storage (Cloudflare R2) & Vercel Deployment

### 7.1 Storage Architecture (`local` vs. `r2`)
The backend uses a provider-switched storage abstraction in [`internal/integrations/storage/`](../../backend/internal/integrations/storage/storage.go) wired via [`NewManagedStorage`](../../backend/internal/integrations/storage/factory.go) in [`cmd/api/main.go`](../../backend/cmd/api/main.go):
- **Development / Docker (`STORAGE_PROVIDER=local`):** Uses `LocalStorageService` rooted at `UPLOAD_DIR` (default `./uploads`). No cloud credentials are required.
- **Production / Vercel (`STORAGE_PROVIDER=r2`):** Uses `R2StorageService` integrated with Cloudflare R2 via AWS SDK for Go v2 (`service/s3` + `feature/s3/transfermanager`). Initializing `r2` never creates or touches `UPLOAD_DIR` on the read-only `/var/task` serverless filesystem.
- **Database:** Neon PostgreSQL (`DATABASE_URL`) continues storing file metadata and `storage_key` references across `organizer_documents`, `event_documents`, and `event_images`.
- **Orphan Reconciliation:** `StorageOrphanSweeper` uses the active `ManagedStorage` instance (`ListKeysOlderThan` + `Delete`) so production orphan sweeps paginate R2 via `ListObjectsV2` and reconcile against Neon PostgreSQL without accessing local disk.

### 7.2 Creating & Configuring a Cloudflare R2 Bucket
1. In the Cloudflare dashboard, navigate to **R2 Object Storage** and create a bucket (e.g., `daftech-prod-media`).
2. **Keep the bucket private:** Do **not** enable unrestricted `r2.dev` public access or attach an unfiltered public domain to the bucket, because private organizer verification documents and event legal permits reside in this bucket.
3. Under **Manage R2 API Tokens**, create an **Object Read & Write** token scoped strictly to that bucket, and record:
   - `R2_ACCOUNT_ID` (Cloudflare account ID)
   - `R2_ACCESS_KEY_ID`
   - `R2_SECRET_ACCESS_KEY`
   - `R2_BUCKET_NAME`
   - `R2_ENDPOINT` (optional; defaults to `https://<R2_ACCOUNT_ID>.r2.cloudflarestorage.com`)

### 7.3 Object Access & Security Model
- **Private Organizer Documents & Event Permits:** Stored privately in R2 (`<uuid>.<ext>` and `events/<event_id>/documents/<uuid>.<ext>`). Never exposed via `R2_PUBLIC_BASE_URL`. Downloaded exclusively through authenticated, role- and ownership-checked backend routes (`/api/v1/organizers/me/documents/:docId`, `/api/v1/admin/organizers/:id/documents/:docId`, `/api/v1/events/:id/documents/:docId`) with `X-Content-Type-Options: nosniff` and `Cache-Control: no-store, no-cache, must-revalidate, private`.
- **Promotional Event Images (`events/<event_id>/images/<uuid>.<ext>`):**
  - Unapproved events (`DRAFT`, `PENDING_REVIEW`, `CHANGES_REQUESTED`, `REJECTED`, `SUSPENDED`) remain restricted to the owning organizer and active admins and are streamed via backend authorization (`Cache-Control: private, no-cache`).
  - Approved events (`APPROVED`) are publicly accessible at `GET /api/v1/events/:id/images/:imgId`.
  - **Recommended (Private Bucket):** Leave `R2_PUBLIC_BASE_URL` empty; the backend streams approved images from R2 with `Cache-Control: public, max-age=3600`.
  - **Optional CDN Redirect (`R2_PUBLIC_BASE_URL`):** Only configure `R2_PUBLIC_BASE_URL` if fronted by a Cloudflare Worker/WAF rule that strictly allows `GET /events/*/images/*` and denies all other paths. When set, `GET /api/v1/events/:id/images/:imgId` issues a `307 Temporary Redirect` to `<R2_PUBLIC_BASE_URL>/events/<event_id>/images/<uuid>.<ext>` **only** for `APPROVED` events.

### 7.4 Required Vercel Environment Variables
Configure the following in the Vercel project settings (never commit real secrets):

| Variable | Value / Notes |
| :--- | :--- |
| `APP_ENV` | `production` |
| `COOKIE_SECURE` | `true` |
| `ENABLE_SWAGGER` | `false` |
| `DATABASE_URL` | Neon PostgreSQL pooled connection string (`sslmode=require`) |
| `JWT_SECRET` | Random secret >= 32 characters |
| `QR_HMAC_SECRETS` | Versioned HMAC keys, e.g. `v1:<secret>` |
| `CORS_ALLOWED_ORIGINS` | Exact HTTPS frontend origin(s), e.g. `https://your-app.vercel.app` |
| `STORAGE_PROVIDER` | `r2` |
| `R2_ACCOUNT_ID` | Your Cloudflare account ID |
| `R2_ACCESS_KEY_ID` | Scoped R2 API token access key |
| `R2_SECRET_ACCESS_KEY` | Scoped R2 API token secret key |
| `R2_BUCKET_NAME` | Target R2 bucket name |
| `R2_ENDPOINT` | Optional; defaults to `https://<R2_ACCOUNT_ID>.r2.cloudflarestorage.com` |
| `R2_PUBLIC_BASE_URL` | Optional; leave empty for private-bucket streaming, or set to path-restricted HTTPS CDN base URL |
| `SKYPAY_MODE` | `live` (with `SKYPAY_BASE_URL`, `SKYPAY_MERCHANT_ID`, `SKYPAY_API_KEY`, `SKYPAY_CALLBACK_SECRET`) |

> [!NOTE]
> Vercel serverless functions enforce a 4.5 MB request/response payload limit. Keep `R2_PUBLIC_BASE_URL` path-restricted for large public images if needed, or ensure client uploads/downloads routed through Vercel functions stay within platform payload limits.

### 7.5 Testing Uploads, Downloads & Deploying to Vercel
1. **Local Verification:**
   ```bash
   cd backend
   go test ./...
   go vet ./...
   ```
   With `STORAGE_PROVIDER=local` and `UPLOAD_DIR=./uploads` in `backend/.env`, run `go run ./cmd/api` and test:
   - Organizer document upload (`POST /api/v1/organizers/me/documents`) and authorized download (`GET /api/v1/organizers/me/documents/:docId`).
   - Event image upload (`POST /api/v1/events/:id/images`) and public retrieval after approval (`GET /api/v1/events/:id/images/:imgId`).
2. **Deploy to Vercel:**
   - Ensure all environment variables in §7.4 are configured in Vercel (**Production** / **Preview** as applicable).
   - Deploy using `vercel --prod` (or via Git integration using [`vercel.json`](../../vercel.json)).
   - Verify startup logs show `database connected successfully` and `storage service initialized` (`provider=r2`) without any `/var/task/uploads` error, and confirm `GET /health` returns HTTP `200`.
