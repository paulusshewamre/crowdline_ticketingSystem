#!/usr/bin/env bash
set -euo pipefail

# Provision the runtime application role (daftech_app) with LOGIN and a
# password supplied via environment variable, without granting database
# ownership or elevated PostgreSQL privileges. Table-level permissions are
# applied separately by migration 000004_permissions.
if [[ -z "${DAFTECH_APP_PASSWORD:-}" ]]; then
    echo "DAFTECH_APP_PASSWORD is not set; skipping daftech_app LOGIN role provisioning."
    exit 0
fi

psql -v ON_ERROR_STOP=1 \
    --username "${POSTGRES_USER}" \
    --dbname "${POSTGRES_DB}" \
    -v app_password="${DAFTECH_APP_PASSWORD}" <<'EOSQL'
SELECT format(
    'CREATE ROLE daftech_app WITH LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION',
    :'app_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'daftech_app')
\gexec

SELECT format(
    'ALTER ROLE daftech_app WITH LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION',
    :'app_password'
)
WHERE EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'daftech_app')
\gexec
EOSQL
