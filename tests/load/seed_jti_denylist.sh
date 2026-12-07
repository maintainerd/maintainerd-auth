#!/usr/bin/env bash
# Populate the JTI denylist with N revoked-token entries (TST-026 case 5), so
# introspect and userinfo are measured with a realistically large denylist.
# Keys use the server's own prefix (internal/platform/cache jti:deny:) and
# expire after an hour like revoked access tokens do.
#
#   REDIS_URL=redis://localhost:6379 tests/load/seed_jti_denylist.sh 100000
#   REDIS_CLI="docker compose exec -T redis redis-cli" ...   # no local redis-cli
set -euo pipefail
n="${1:-100000}"
redis="${REDIS_URL:-redis://localhost:6379}"
for i in $(seq 1 "$n"); do
  printf 'SET jti:deny:load-%s 1 EX 3600\r\n' "$i"
done | ${REDIS_CLI:-redis-cli -u "$redis"} --pipe
echo "seeded $n denylist entries"
