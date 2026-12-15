#!/usr/bin/env bash
set -euo pipefail

# Provision the runtime application role (crowdline_app) with LOGIN and a
# password supplied via environment variable, without granting database
# ownership or elevated PostgreSQL privileges. Table-level permissions are
# applied separately by migration 000004_permissions.
if [[ -z "${CROWDLINE_APP_PASSWORD:-}" ]]; then
    echo "CROWDLINE_APP_PASSWORD is not set; skipping crowdline_app LOGIN role provisioning."
    exit 0
fi

psql -v ON_ERROR_STOP=1 \
    --username "${POSTGRES_USER}" \
    --dbname "${POSTGRES_DB}" \
    -v app_password="${CROWDLINE_APP_PASSWORD}" <<'EOSQL'
SELECT format(
    'CREATE ROLE crowdline_app WITH LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION',
    :'app_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'crowdline_app')
\gexec

SELECT format(
    'ALTER ROLE crowdline_app WITH LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION',
    :'app_password'
)
WHERE EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'crowdline_app')
\gexec
EOSQL
