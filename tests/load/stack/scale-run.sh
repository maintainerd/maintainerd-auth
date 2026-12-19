#!/usr/bin/env bash
# The scale run (TST-030) on a stack seeded by up.sh and scale-seed.sh, with
# COMPOSE_FILE=compose.yml:compose.scale.yml. In order:
#   1. the refresh-token purge, timed, with the app still down (it is the
#      production statement, batch by batch; see purge_sql below);
#   2. the app starts; fresh admin and service tokens;
#   3. auth_load.js, oauth_load.js, oauth_code_introspect_load.js (SCENARIO=scale: 10x
#      the smoke rate, plus user search and a deep keyset page) and pdp_ghz.sh (10x);
#   4. table and index sizes, the HOT-update ratio on users;
#   5. scale_report.py build: report.json and report.md in .run/results/. The workflow then
#      compares report.json with the last run's (scale_report.py compare) and fails on a regression.
# Every step runs; a crossed k6 threshold fails the step but not the measurements.
# Needs curl, jq, ghz and grpcurl on PATH (pdp_ghz.sh).
set -uo pipefail
cd "$(dirname "$0")" || exit 1
results=.run/results
summary=$results/summary.md
# shellcheck source=/dev/null # written by scale-seed.sh
. "$results/seed.env"
RATE_MULT=${RATE_MULT:-10}
SETTLE=${SETTLE:-20} # seconds between steps
REUSE_WINDOW_HOURS=${REUSE_WINDOW_HOURS:-24} # the REFRESH_TOKEN_REUSE_WINDOW default
status=0
log() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }
psql_() { docker compose exec -T postgres psql -X -q -v ON_ERROR_STOP=1 -U maintainerd -d maintainerd "$@"; }
scalar() { psql_ -At -c "$1"; }
printf '| Step | Result |\n|---|---|\n' > "$summary"
step() {
  local name="$1"; shift
  sleep "$SETTLE"
  echo "::group::$name"
  if "$@"; then echo "| $name | pass |" >> "$summary"; else echo "| $name | **FAIL** |" >> "$summary"; status=1; fi
  echo "::endgroup::"
}

# ── 1. Purge ─────────────────────────────────────────────────────────────────
# The statement oauth.DeleteExpired sends through database.DeleteInBatches
# (internal/oauth/repository_refresh_token.go; its predicate is pinned by
# TestRefreshTokenRepo_DeleteExpired_Predicate): batches of CleanupBatchSize
# (10000) by primary key, each its own transaction, until one deletes fewer.
# shortcut: a SQL copy of the Go statement, not the Go call; upgrade when the
# server has a one-shot purge command.
# shellcheck disable=SC2329 # run through step()
purge_sql() {
  cat <<SQL
CREATE OR REPLACE PROCEDURE scale_purge(INOUT total bigint DEFAULT 0) LANGUAGE plpgsql AS \$\$
DECLARE
  n bigint;
  expired_before timestamptz := clock_timestamp();
  revoked_before timestamptz := clock_timestamp() - interval '$REUSE_WINDOW_HOURS hours';
BEGIN
  LOOP
    DELETE FROM oauth_refresh_tokens WHERE oauth_refresh_token_id IN (
      SELECT oauth_refresh_token_id FROM oauth_refresh_tokens
       WHERE expires_at < expired_before OR (is_revoked = true AND revoked_at < revoked_before) LIMIT 10000);
    GET DIAGNOSTICS n = ROW_COUNT;
    total := total + n;
    COMMIT;
    EXIT WHEN n < 10000;
  END LOOP;
END \$\$;
SQL
}
# shellcheck disable=SC2329 # run through step()
purge() {
  local before after_expired only_revoked t0 t1
  before=$(scalar "SELECT count(*) FROM oauth_refresh_tokens")
  only_revoked=$(scalar "SELECT count(*) FROM oauth_refresh_tokens WHERE expires_at >= now() AND is_revoked AND revoked_at < now() - interval '$REUSE_WINDOW_HOURS hours'")
  after_expired=$(scalar "SELECT count(*) FROM oauth_refresh_tokens WHERE expires_at < now()")
  purge_sql | psql_ >/dev/null
  t0=$(date +%s.%N)
  psql_ -c "CALL scale_purge()" >/dev/null
  t1=$(date +%s.%N)
  psql_ -c "DROP PROCEDURE scale_purge(bigint)" >/dev/null
  local left; left=$(scalar "SELECT count(*) FROM oauth_refresh_tokens")
  jq -n --argjson before "$before" --argjson left "$left" --argjson expired "$after_expired" --argjson revoked_only "$only_revoked" \
    --arg secs "$(awk -v a="$t1" -v b="$t0" 'BEGIN { printf "%.2f", a - b }')" \
    '{rows_before: $before, rows_after: $left, deleted: ($before - $left), expired_rows: $expired, revoked_only_rows: $revoked_only, seconds: ($secs | tonumber)}' \
    > "$results/purge.json"
  cat "$results/purge.json"
  # The purge left dead tuples: vacuum and re-analyze as autovacuum would, before measuring.
  psql_ -c "SET maintenance_work_mem = '1GB'" -c "VACUUM (ANALYZE) oauth_refresh_tokens"
}
log "purge"
SETTLE=0 step "refresh-token purge" purge

# ── 2. Start the app ─────────────────────────────────────────────────────────
log "starting the app"
docker compose up -d --wait --wait-timeout 300 auth edge || { echo "the stack did not come up"; exit 1; }
docker compose run --rm seed refresh || { echo "could not mint fresh tokens"; exit 1; }

# ── 3. Load ──────────────────────────────────────────────────────────────────
# Probes: a rare term (one user), a common term (a last name: 5 % of the users)
# and a cursor halfway down the tenant's users, newest first.
tenant=$(scalar "SELECT tenant_id FROM tenants WHERE name = 'stack'")
mid=$((SCALE / 2))
rare="scale_$mid"
common="last7"
cursor=$(scalar "SELECT translate(rtrim(encode(convert_to((extract(epoch FROM created_at) * 1000000)::bigint || '.' || user_id, 'UTF8'), 'base64'), '='), '+/', '-_')
                   FROM users WHERE tenant_id = $tenant AND username = 'scale_$mid'")
[ -n "$cursor" ] || { echo "no user scale_$mid: was scale-seed.sh run with this SCALE?"; exit 1; }
psql_ -c "SELECT pg_stat_reset_single_table_counters('users'::regclass)" >/dev/null

# Run through the same stack and token plumbing as smoke.sh. A pause between
# scripts lets the previous one's queue drain, so one step does not skew the next.
load=(-e SCENARIO=scale -e "RATE_MULT=$RATE_MULT")
step "auth_load.js (scale)" ./k6.sh auth_load.js "${load[@]}" -e "SEARCH_RARE=$rare" -e "SEARCH_COMMON=$common" -e "DEEP_CURSOR=$cursor"
step "oauth_load.js (scale)" ./k6.sh oauth_load.js "${load[@]}"
step "JTI denylist: 100k entries" env REDIS_CLI="docker compose exec -T redis redis-cli" ../seed_jti_denylist.sh 100000
step "oauth_code_introspect_load.js (scale)" ./k6.sh oauth_code_introspect_load.js "${load[@]}"

set -a
# shellcheck source=/dev/null # generated by up.sh
. .run/seed.env
set +a
# 10x the smoke's 8 rps; the service's budget is raised in compose.scale.yml.
# The limit is the smoke's p95 < 5 ms: a miss fails the step, the number is still recorded.
# shellcheck disable=SC2016 # expanded by the inner bash
step "pdp_ghz.sh ($((8 * RATE_MULT)) rps)" bash -c 'GHZ_RPS=$((8 * '"$RATE_MULT"')) INTERNAL=http://127.0.0.1:8080 GRPC_ADDR=localhost:50051 GRPC_TLS_ARGS="--cacert .run/ca.crt" \
  ../pdp_ghz.sh 2>&1 | tee .run/results/pdp_ghz.log; exit "${PIPESTATUS[0]}"'

# ── 4. Sizes and HOT ratio ───────────────────────────────────────────────────
log "sizes"
sleep 2 # the stats collector flushes on a short delay
psql_ -At <<'SQL' > "$results/sizes.json"
WITH rels AS (
  SELECT t, r FROM (VALUES ('users', 'users'::regclass), ('profiles', 'profiles'::regclass),
                           ('user_identities', 'user_identities'::regclass), ('user_sessions', 'user_sessions'::regclass),
                           ('oauth_refresh_tokens', 'oauth_refresh_tokens'::regclass)) v(t, r)
  UNION ALL SELECT 'auth_events', inhrelid FROM pg_inherits WHERE inhparent = 'auth_events'::regclass)
SELECT json_build_object(
  'tables', (SELECT json_object_agg(t, json_build_object('rows', n, 'table_bytes', tb, 'index_bytes', ib))
               FROM (SELECT t, sum((SELECT reltuples FROM pg_class WHERE oid = r))::bigint n,
                            sum(pg_relation_size(r)) tb, sum(pg_indexes_size(r)) ib FROM rels GROUP BY t) q),
  'indexes', (SELECT json_agg(json_build_object('name', indexrelname, 'table', relname, 'bytes', b))
                FROM (SELECT indexrelname, relname, pg_relation_size(indexrelid) b FROM pg_stat_user_indexes
                       ORDER BY 3 DESC LIMIT 12) i),
  'event_partitions', (SELECT json_agg(json_build_object('name', c.relname, 'rows', c.reltuples::bigint) ORDER BY c.relname)
                         FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid WHERE i.inhparent = 'auth_events'::regclass AND c.reltuples > 0),
  'users_hot', (SELECT json_build_object('updates', n_tup_upd, 'hot_updates', n_tup_hot_upd, 'fillfactor', (SELECT reloptions::text FROM pg_class WHERE oid = 'users'::regclass))
                  FROM pg_stat_user_tables WHERE relname = 'users'),
  'database_bytes', pg_database_size(current_database()));
SQL
cat "$results/sizes.json"

# ── 5. Report ────────────────────────────────────────────────────────────────
cat "$summary"
python3 -I scale_report.py build "$results" || status=1
exit $status
