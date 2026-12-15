#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d /tmp/crowdline-e2e.XXXXXX)"
API_PID=""
FE_PID=""

cleanup() {
  local exit_code=$?
  if [[ -n "${FE_PID}" ]]; then
    kill "${FE_PID}" 2>/dev/null || true
    wait "${FE_PID}" 2>/dev/null || true
  fi
  if [[ -n "${API_PID}" ]]; then
    kill "${API_PID}" 2>/dev/null || true
    wait "${API_PID}" 2>/dev/null || true
  fi
  rm -rf "${TMP_DIR}"
  (cd "${ROOT_DIR}" && docker compose --profile test down >/dev/null 2>&1 || true)
  exit "${exit_code}"
}
trap cleanup EXIT

cd "${ROOT_DIR}"
docker compose --profile test up -d --wait postgres-test

DB_URL="postgres://crowdline_test:crowdline_test_local@127.0.0.1:15432/crowdline_isolated_test?sslmode=disable"
migrate -path "${ROOT_DIR}/backend/migrations" -database "${DB_URL}" up

(
  cd "${ROOT_DIR}/backend"
  go build -o "${TMP_DIR}/api" ./cmd/api
  go build -o "${TMP_DIR}/seed-admin" ./cmd/seed-admin
)

export APP_ENV=development
export APP_PORT=8080
export DATABASE_URL="${DB_URL}"
export JWT_SECRET="e2e-jwt-secret-0123456789abcdef0123456789abcdef"
export QR_HMAC_SECRETS="v1:e2e-qr-hmac-secret-0123456789abcdef"
export CORS_ALLOWED_ORIGINS="http://127.0.0.1:4200,http://localhost:4200"
export COOKIE_SECURE=false
export ENABLE_SWAGGER=false
export UPLOAD_DIR="${TMP_DIR}/uploads"
export SKYPAY_MODE=mock
export SKYPAY_CALLBACK_SECRET="e2e-skypay-callback-secret"
export DEFAULT_GLOBAL_COMMISSION_RATE="5.00"
export DEFAULT_CURRENCY="ETB"
export SEED_ADMIN_FULL_NAME="Crowdline System Admin"
export SEED_ADMIN_EMAIL="${E2E_ADMIN_EMAIL:-admin@crowdline.et}"
export SEED_ADMIN_PASSWORD="${E2E_ADMIN_PASSWORD:-CrowdlineAdmin#2026!}"

"${TMP_DIR}/seed-admin"

"${TMP_DIR}/api" >"${TMP_DIR}/api.log" 2>&1 &
API_PID=$!

for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8080/health >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS http://127.0.0.1:8080/health >/dev/null

(
  cd "${ROOT_DIR}/frontend"
  npx ng serve --host 127.0.0.1 --port 4200 >"${TMP_DIR}/frontend.log" 2>&1
) &
FE_PID=$!

for _ in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:4200/events >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS http://127.0.0.1:4200/events >/dev/null

cd "${ROOT_DIR}/e2e"
E2E_BASE_URL="http://127.0.0.1:4200" npx playwright test "$@"
