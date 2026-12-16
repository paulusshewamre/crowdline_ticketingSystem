# Crowdline Event Ticketing Management System

An event ticketing management platform built with:

- Backend: Go, Gin, GORM
- Frontend: Angular
- Database: PostgreSQL
- Payment Gateway: SkyPay

## Project Structure

- `backend/` - Go REST API
- `frontend/` - Angular application
- `docs/` - Project documentation (Phase 1 v4.0 authoritative baseline in `docs/phase1/`)
- `docker/` - Docker PostgreSQL initialization scripts

## Local Database Setup

### Development Database (`crowdline_dev` on `127.0.0.1:5432`)

Start the development PostgreSQL container:

```bash
CROWDLINE_APP_PASSWORD="replace-with-crowdline-app-password" docker compose up -d postgres
```

Stop the development container (preserving data volume):

```bash
docker compose stop postgres
```

Run database migrations as the migration owner (`crowdline`):

```bash
migrate -path backend/migrations \
  -database "postgres://crowdline:crowdline_local_dev@127.0.0.1:5432/crowdline_dev?sslmode=disable" up
```

> **Role separation:** `crowdline` owns the database and runs `golang-migrate` migrations. The API runtime connects as `crowdline_app` (`DATABASE_URL` in `backend/.env`), which has `LOGIN` provisioned by `docker/postgres/init/02-create-app-role.sh` and restricted DML permissions (including `SELECT, INSERT` only on `audit_logs`) enforced by migration `000004_permissions`.

### Isolated Integration-Test Database (`crowdline_isolated_test` on `127.0.0.1:15432`)

Start the isolated test PostgreSQL container (ephemeral `tmpfs` storage, separate port and credentials):

```bash
docker compose --profile test up -d postgres-test
```

Run the full backend unit + PostgreSQL integration/concurrency/migration test suite sequentially (`-p 1` avoids cross-package cleanup collisions on the shared test DB):

```bash
cd backend
TEST_DATABASE_URL="postgres://crowdline_test:crowdline_test_local@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable" \
TEST_MIGRATION_LIFECYCLE=1 \
go test -v -count=1 -run TestMigrationsLifecycle ./tests/
TEST_DATABASE_URL="postgres://crowdline_test:crowdline_test_local@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable" \
go test -v -count=1 -race -p 1 ./...
```

Stop and remove the isolated test container:

```bash
docker compose --profile test down
```

## Backend Verification & Run

Run the Go REST API locally (requires `backend/.env` and running `postgres`):

```bash
cd backend
go run ./cmd/api
```

- **Local file storage (default):** `STORAGE_PROVIDER=local` and `UPLOAD_DIR=./uploads` store uploaded files on the local filesystem.
- **Production object storage (Cloudflare R2 on Vercel):** Set `STORAGE_PROVIDER=r2` along with `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET_NAME` (and optional `R2_ENDPOINT` / `R2_PUBLIC_BASE_URL`). See [deployment-and-backup-runbook.md](docs/operations/deployment-and-backup-runbook.md#7-production-cloud-file-storage-cloudflare-r2--vercel-deployment) for full R2 bucket setup, security rules, and Vercel deployment instructions.

- Health check: `GET http://127.0.0.1:8080/health`
- Swagger UI (when `ENABLE_SWAGGER=true`): `http://127.0.0.1:8080/swagger/index.html`

Run formatting, static analysis, and vulnerability checks:

```bash
cd backend
gofmt -l .
go vet ./...
govulncheck ./...
```

## Frontend Verification & Build

```bash
cd frontend
npx ng test --watch=false
npm run build
```

## Containerized Full-Stack Stack & Operations

Start the complete containerized stack (`postgres`, `migrate`, `api`, `frontend` on `http://127.0.0.1:8081`):

```bash
# Plain-HTTP local container testing (allows http://localhost cookies and mock SkyPay checkout):
APP_ENV=development COOKIE_SECURE=false SKYPAY_MODE=mock \
  docker compose --profile app up -d --build

# Seed the initial system administrator (one-shot):
SEED_ADMIN_EMAIL="admin@crowdline.et" \
SEED_ADMIN_PASSWORD="CrowdlineAdmin#2026!" \
  docker compose --profile seed run --rm seed-admin
```

For production TLS defaults (`APP_ENV=production`, `COOKIE_SECURE=true`), database backup/restore drills, `QR_HMAC_SECRETS` key rotation, sweeper monitoring, and `UR-01` SkyPay live cutover steps, see [deployment-and-backup-runbook.md](docs/operations/deployment-and-backup-runbook.md).

## End-to-End Playwright Suite

Run the full Playwright E2E suite against the ephemeral test stack:

```bash
./e2e/run-e2e.sh
```
