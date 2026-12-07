#!/usr/bin/env bash
# Restore drill (PLT-038), run nightly in CI and by hand before a release.
# See docs/operations/backup-and-restore.md.
#
#   1. boot auth on an empty database, first-run setup, sign the admin in,
#      rotate the signing key (its private half is sealed with
#      APP_ENCRYPTION_KEY), sign in again;
#   2. pg_dump the live database (an online backup);
#   3. restore it into a fresh database, `auth migrate` (nothing to apply),
#      boot auth on it with MIGRATE_ON_BOOT=false and an empty Redis;
#   4. the seeded admin signs in with the rotated key, and every token from
#      before the dump verifies against the restored JWKS.
#
# Needs a Postgres it may create databases on (PGHOST, PGPORT, PGUSER,
# PGPASSWORD), Redis (REDIS_URL), go, openssl, curl and python3.
#   AUTH_BIN=path      use this binary instead of building ./cmd/server
#   PG_WRAP="docker run --rm -i --network host -e PGPASSWORD postgres:17-alpine"
#                      run pg_dump/pg_restore/psql through this prefix, when
#                      the local client is older than the server
set -euo pipefail

export PGHOST="${PGHOST:-127.0.0.1}" PGPORT="${PGPORT:-5432}" PGUSER="${PGUSER:-postgres}" PGPASSWORD="${PGPASSWORD:-postgres}"
REDIS_URL="${REDIS_URL:-redis://127.0.0.1:6379}"
SOURCE_DB=restore_drill_source
TARGET_DB=restore_drill_target
PG_WRAP="${PG_WRAP:-}"
root="$(cd "$(dirname "$0")/.." && pwd)"

work="$(mktemp -d)"
chmod 700 "$work"
auth_pid=""
cleanup() {
  if [ -n "$auth_pid" ]; then kill "$auth_pid" 2>/dev/null || true; wait "$auth_pid" 2>/dev/null || true; fi
  rm -rf "$work"
}
trap cleanup EXIT

pg() { $PG_WRAP "$@"; } # word-splitting PG_WRAP is the point
psql_admin() { pg psql -v ON_ERROR_STOP=1 -q -d postgres -c "$1"; }

if [ -z "${AUTH_BIN:-}" ]; then
  (cd "$root" && go build -o "$work/auth" ./cmd/server)
  AUTH_BIN="$work/auth"
fi

# One restore unit: the database and the keys that seal what is in it.
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$work/jwt.pem" 2>/dev/null
openssl pkey -in "$work/jwt.pem" -pubout -out "$work/jwt.pub" 2>/dev/null
export JWT_PRIVATE_KEY="$(cat "$work/jwt.pem")" JWT_PUBLIC_KEY="$(cat "$work/jwt.pub")"
export APP_ENCRYPTION_KEY="base64:$(openssl rand -base64 32)" HMAC_SECRET_KEY="base64:$(openssl rand -base64 32)"
export SETUP_BOOTSTRAP_TOKEN="$(openssl rand -hex 32)"
export APP_ENV=development COOKIE_SECURE=false LOG_LEVEL=warn \
  APP_PUBLIC_HOSTNAME=http://127.0.0.1:8081 APP_PRIVATE_HOSTNAME=http://127.0.0.1:8080 \
  APP_FRONTEND_IDENTITY_HOSTNAME=http://127.0.0.1:3001 APP_FRONTEND_CONSOLE_HOSTNAME=http://127.0.0.1:3000 \
  DB_HOST="$PGHOST" DB_PORT="$PGPORT" DB_USER="$PGUSER" DB_PASSWORD="$PGPASSWORD" DB_SSLMODE=disable

start_auth() { # db redis-db log
  (cd "$work" && DB_NAME="$1" REDIS_ADDR="$REDIS_URL/$2" exec "$AUTH_BIN") >"$3" 2>&1 &
  auth_pid=$!
  for _ in $(seq 1 120); do
    if curl -fsS -o /dev/null http://127.0.0.1:8080/readyz 2>/dev/null; then return 0; fi
    if ! kill -0 "$auth_pid" 2>/dev/null; then break; fi
    sleep 1
  done
  echo "✗ auth did not become ready on $1; last log lines:" >&2
  tail -n 40 "$3" >&2
  exit 1
}
stop_auth() {
  kill -TERM "$auth_pid"
  wait "$auth_pid" || true
  auth_pid=""
}

psql_admin "DROP DATABASE IF EXISTS $SOURCE_DB"
psql_admin "DROP DATABASE IF EXISTS $TARGET_DB"
psql_admin "CREATE DATABASE $SOURCE_DB"

echo "• seeding $SOURCE_DB"
start_auth "$SOURCE_DB" 1 "$work/source.log"
python3 -I "$root/scripts/restore_drill.py" seed "$work/state.json"

echo "• pg_dump of the live database"
pg pg_dump --format=custom --no-owner --dbname="$SOURCE_DB" >"$work/backup.dump"
stop_auth
echo "  $(wc -c <"$work/backup.dump") bytes"

echo "• restoring into $TARGET_DB"
psql_admin "CREATE DATABASE $TARGET_DB"
pg pg_restore --no-owner --exit-on-error --dbname="$TARGET_DB" <"$work/backup.dump"
(cd "$work" && DB_NAME="$TARGET_DB" REDIS_ADDR="$REDIS_URL/2" "$AUTH_BIN" migrate) >"$work/migrate.log" 2>&1 \
  || { echo "✗ auth migrate failed on the restored database" >&2; cat "$work/migrate.log" >&2; exit 1; }

echo "• booting auth on the restored database (MIGRATE_ON_BOOT=false, empty Redis)"
MIGRATE_ON_BOOT=false start_auth "$TARGET_DB" 2 "$work/target.log"
python3 -I "$root/scripts/restore_drill.py" verify "$work/state.json"
stop_auth

psql_admin "DROP DATABASE $SOURCE_DB"
psql_admin "DROP DATABASE $TARGET_DB"
echo "✓ restore drill passed"
