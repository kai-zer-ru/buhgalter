#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DATA_DIR="${BUHGALTER_E2E_DATA_DIR:-$(mktemp -d)}"
export BUHGALTER_DATA_DIR="$DATA_DIR"
export BUHGALTER_DB_PATH="${DATA_DIR}/buhgalter.db"
export BUHGALTER_ADDR="${BUHGALTER_ADDR:-:9876}"
BASE_URL="${BUHGALTER_DATABASE_URL:-postgres://buhgalter:buhgalter@127.0.0.1:5432/buhgalter?sslmode=disable}"
SCHEMA="e2e$(date +%s)$RANDOM"
if command -v psql >/dev/null 2>&1; then
	psql "$BASE_URL" -v ON_ERROR_STOP=1 -c "CREATE SCHEMA ${SCHEMA}"
elif docker exec buhgalter-pg-dev psql -U buhgalter -d buhgalter -c "CREATE SCHEMA ${SCHEMA}" >/dev/null; then
	:
else
	echo "e2e-server: cannot create postgres schema (need psql or buhgalter-pg-dev)" >&2
	exit 1
fi
export BUHGALTER_DATABASE_URL="${BASE_URL}&options=-csearch_path%3D${SCHEMA}"
if [[ "$BASE_URL" != *"?"* ]]; then
	export BUHGALTER_DATABASE_URL="${BASE_URL}?options=-csearch_path%3D${SCHEMA}"
fi
export BUHGALTER_STATIC_EMBED=true
export BUHGALTER_E2E=1
export BUHGALTER_LOG_DIR="${DATA_DIR}/logs"
export BUHGALTER_LOCALES_DIR="${ROOT}/server/locales"

BIN="${ROOT}/bin/buhgalter"
if [[ ! -x "$BIN" ]]; then
	echo "e2e-server: run 'make build' first (missing $BIN)" >&2
	exit 1
fi

echo "e2e-server: data=$DATA_DIR addr=$BUHGALTER_ADDR" >&2
cd "$ROOT"
exec "$BIN"
