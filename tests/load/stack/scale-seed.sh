#!/usr/bin/env bash
# Bulk-seeds the CI stack (up.sh) to production-like volume inside Postgres
# (TST-030), never through the API. Rows come from generate_series (../scale/seed.sql):
#   - SCALE users (default 1,000,000) in the stack tenant, each with an identity and a
#     default profile, SESSIONS_PER_USER sessions, TOKENS_PER_USER refresh tokens
#     spread over the 7-day purge window and EVENTS_PER_USER auth_events spread
#     over EVENT_DAYS days (several monthly partitions);
#   - OTHER_USERS (default 100,000) users with identities and profiles in a second tenant.
# 10M users with 20 tokens each does not fit a standard runner (see
# docs/operations/load-testing.md "Scale baseline"); SCALE says how many to seed.
# Postgres is tuned for the bulk load (memory, WAL, synchronous_commit=off in the
# seed sessions only), then VACUUM ANALYZE. Ends by checking the row counts. The
# app (auth, edge) is left stopped; scale-run.sh starts it.
set -euo pipefail
cd "$(dirname "$0")"
SCALE=${SCALE:-1000000}
OTHER_USERS=${OTHER_USERS:-100000}
SESSIONS_PER_USER=${SESSIONS_PER_USER:-5}
TOKENS_PER_USER=${TOKENS_PER_USER:-20}
EVENTS_PER_USER=${EVENTS_PER_USER:-5}
EVENT_DAYS=${EVENT_DAYS:-180}
CHUNK=${CHUNK:-250000}
SHARED_BUFFERS=${SHARED_BUFFERS:-4GB}
EFFECTIVE_CACHE_SIZE=${EFFECTIVE_CACHE_SIZE:-10GB}
results=.run/results
mkdir -p "$results"

# Fail before loading hours of data into a disk that cannot hold it. Bytes per row
# (heap + indexes) measured at 100k users (docs/operations/load-testing.md, "Scale
# baseline"): 1,600 per user with its identity and profile, 610 per refresh token,
# 350 per session, 560 per auth event; plus 8 GB of WAL (max_wal_size) and 2 GB slack.
estimate=$(( SCALE * (1600 + 610 * TOKENS_PER_USER + 350 * SESSIONS_PER_USER + 560 * EVENTS_PER_USER) + OTHER_USERS * 1600 ))
need=$(( estimate + 10 * 1024 * 1024 * 1024 ))
avail=$(df --output=avail -B1 "$(docker info -f '{{.DockerRootDir}}')" | tail -1 | tr -d ' ')
echo "estimated data $((estimate / 1024 / 1024)) MiB, with WAL and slack $((need / 1024 / 1024)) MiB; free $((avail / 1024 / 1024)) MiB"
[ "$avail" -ge "$need" ] || { echo "FAIL: not enough disk for SCALE=$SCALE; lower SCALE (or TOKENS_PER_USER)"; exit 1; }

psql_() { docker compose exec -T -e PGOPTIONS="${PGOPTIONS:-}" postgres psql -X -q -v ON_ERROR_STOP=1 -U maintainerd -d maintainerd "$@"; }
scalar() { psql_ -At -c "$1"; }
log() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }

# A second tenant through the API (the tenant row and its identity provider are
# small); its 100k users are bulk-seeded below.
if [ "$(scalar "SELECT count(*) FROM tenants WHERE name = 'scale-b'")" = 0 ]; then
  curl -fsS -X POST http://127.0.0.1:8080/api/v1/tenants/ -H "Authorization: Bearer $(cat .run/admin.token)" \
    -H 'Content-Type: application/json' -d '{"name":"scale-b","display_name":"Scale B","description":"TST-030 second tenant"}' >/dev/null
fi

# The app stays down while the database is bulk-loaded and purged: its 5-minute
# cleanup runner would delete the seeded purge backlog under the seed and the
# measurement. scale-run.sh starts it again.
docker compose stop edge auth >/dev/null

# Production-like memory (shared_buffers needs a restart), and WAL room for the bulk load.
psql_ -c "ALTER SYSTEM SET shared_buffers = '$SHARED_BUFFERS'" \
      -c "ALTER SYSTEM SET effective_cache_size = '$EFFECTIVE_CACHE_SIZE'" \
      -c "ALTER SYSTEM SET maintenance_work_mem = '1GB'" \
      -c "ALTER SYSTEM SET max_wal_size = '8GB'" \
      -c "ALTER SYSTEM SET checkpoint_timeout = '30min'" \
      -c "ALTER SYSTEM SET track_io_timing = on"
docker compose restart postgres >/dev/null
for _ in $(seq 1 60); do docker compose exec -T postgres pg_isready -U maintainerd >/dev/null 2>&1 && break; sleep 1; done

ids() { # <tenant name> -> "tenant_id idp_id client_id"
  scalar "SELECT t.tenant_id, (SELECT identity_provider_id FROM identity_providers i WHERE i.tenant_id = t.tenant_id AND i.is_system LIMIT 1),
                 (SELECT min(client_id) FROM clients c WHERE c.tenant_id = t.tenant_id) FROM tenants t WHERE t.name = '$1'" | tr '|' ' '
}
read -r main_tenant main_idp main_client <<<"$(ids stack)"
read -r other_tenant other_idp other_client <<<"$(ids scale-b)"
[ -n "$main_tenant" ] && [ -n "$other_tenant" ] || { echo "the stack and scale-b tenants must exist (up.sh)"; exit 1; }
# The scale client the sessions and tokens belong to: the SPA the nightly smoke refreshes through.
main_client=$(scalar "SELECT client_id FROM clients WHERE tenant_id = $main_tenant AND name = 'load-spa'")

# auth_events has no default partition: one per month of the event window, as the partition manager names them.
psql_ <<SQL
DO \$\$
DECLARE m DATE;
BEGIN
  FOR m IN SELECT generate_series(date_trunc('month', now() - interval '$EVENT_DAYS days')::date, date_trunc('month', now())::date, interval '1 month')::date LOOP
    EXECUTE format('CREATE TABLE IF NOT EXISTS %I PARTITION OF auth_events FOR VALUES FROM (%L) TO (%L)',
                   'auth_events_y' || to_char(m, 'YYYY') || 'm' || to_char(m, 'MM'), m::timestamptz, (m + interval '1 month')::timestamptz);
  END LOOP;
END \$\$;
SQL

# Bulk-load session settings: no fsync wait, big sorts for index builds, no statement timeout.
export PGOPTIONS='-c synchronous_commit=off -c maintenance_work_mem=1GB -c statement_timeout=0'
seed_users() { # tenant idp client prefix total sessions tokens events
  local lo=1 hi
  while [ "$lo" -le "$5" ]; do
    hi=$((lo + CHUNK - 1)); [ "$hi" -gt "$5" ] && hi=$5
    psql_ -v tenant_id="$1" -v idp_id="$2" -v client_id="$3" -v prefix="$4" -v lo="$lo" -v hi="$hi" \
          -v sessions="$6" -v tokens="$7" -v events="$8" -v window_days="$EVENT_DAYS" < ../scale/seed.sql
    log "$4: users $hi / $5"
    lo=$((hi + 1))
  done
}
start=$(date +%s)
seed_users "$main_tenant" "$main_idp" "$main_client" scale "$SCALE" "$SESSIONS_PER_USER" "$TOKENS_PER_USER" "$EVENTS_PER_USER"
seed_users "$other_tenant" "$other_idp" "$other_client" other "$OTHER_USERS" 0 0 0
seeded=$(( $(date +%s) - start ))
log "seeded in ${seeded}s; VACUUM ANALYZE"
unset PGOPTIONS
t=$(date +%s)
psql_ -c "SET maintenance_work_mem = '1GB'" -c "VACUUM (ANALYZE)"
vacuum=$(( $(date +%s) - t ))

# The row counts the seed promises (TST-030 test 1).
expect() { # <what> <expected> <sql>
  local got; got=$(scalar "$3")
  [ "$got" = "$2" ] || { echo "FAIL: $1: expected $2, got $got"; exit 1; }
}
expect "users in the main tenant" "$SCALE" "SELECT count(*) FROM users WHERE tenant_id = $main_tenant AND username LIKE 'scale\\_%'"
expect "users in the second tenant" "$OTHER_USERS" "SELECT count(*) FROM users WHERE tenant_id = $other_tenant AND username LIKE 'other\\_%'"
expect "default profiles" "$((SCALE + OTHER_USERS))" "SELECT count(*) FROM profiles p JOIN users u USING (user_id) WHERE p.is_default AND (u.username LIKE 'scale\\_%' OR u.username LIKE 'other\\_%')"
expect "sessions" "$((SCALE * SESSIONS_PER_USER))" "SELECT count(*) FROM user_sessions s JOIN users u USING (user_id) WHERE u.username LIKE 'scale\\_%'"
expect "refresh tokens" "$((SCALE * TOKENS_PER_USER))" "SELECT count(*) FROM oauth_refresh_tokens t JOIN users u USING (user_id) WHERE u.username LIKE 'scale\\_%'"
expect "auth events" "$((SCALE * EVENTS_PER_USER))" "SELECT count(*) FROM auth_events e JOIN users u ON u.user_id = e.target_user_id WHERE u.username LIKE 'scale\\_%'"
partitions=$(scalar "SELECT count(*) FROM pg_inherits WHERE inhparent = 'auth_events'::regclass AND pg_relation_size(inhrelid) > 0")
[ "$EVENTS_PER_USER" = 0 ] || [ "$partitions" -ge 2 ] || { echo "FAIL: auth_events rows landed in $partitions partition(s)"; exit 1; }

cat > "$results/seed.env" <<ENV
SCALE=$SCALE
OTHER_USERS=$OTHER_USERS
SESSIONS_PER_USER=$SESSIONS_PER_USER
TOKENS_PER_USER=$TOKENS_PER_USER
EVENTS_PER_USER=$EVENTS_PER_USER
SEED_SECONDS=$seeded
VACUUM_SECONDS=$vacuum
ENV
log "OK: $SCALE + $OTHER_USERS users, $((SCALE * TOKENS_PER_USER)) refresh tokens, $((SCALE * EVENTS_PER_USER)) events in $partitions partitions"
