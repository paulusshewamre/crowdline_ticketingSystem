# DAFTech Event Ticketing Management System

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

### Development Database (`daftech_dev` on `127.0.0.1:5432`)

Start the development PostgreSQL container:

```bash
DAFTECH_APP_PASSWORD="replace-with-daftech-app-password" docker compose up -d postgres
```

Stop the development container (preserving data volume):

```bash
docker compose stop postgres
```

Run database migrations as the migration owner (`daftech`):

```bash
migrate -path backend/migrations \
  -database "postgres://daftech:daftech_local_dev@127.0.0.1:5432/daftech_dev?sslmode=disable" up
```

> **Role separation:** `daftech` owns the database and runs `golang-migrate` migrations. The API runtime connects as `daftech_app` (`DATABASE_URL` in `backend/.env`), which has `LOGIN` provisioned by `docker/postgres/init/02-create-app-role.sh` and restricted DML permissions (including `SELECT, INSERT` only on `audit_logs`) enforced by migration `000004_permissions`.

### Isolated Integration-Test Database (`daftech_isolated_test` on `127.0.0.1:15432`)

Start the isolated test PostgreSQL container (ephemeral `tmpfs` storage, separate port and credentials):

```bash
docker compose --profile test up -d postgres-test
```

Run the full backend unit + PostgreSQL integration/concurrency/migration test suite:

```bash
cd backend
TEST_DATABASE_URL="postgres://daftech_test:daftech_test_local@127.0.0.1:15432/daftech_isolated_test?sslmode=disable" \
TEST_MIGRATION_LIFECYCLE=1 \
go test -v -race ./...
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
npx ng build
```
