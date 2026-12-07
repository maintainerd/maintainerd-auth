#!/usr/bin/env bash
# Starts and seeds the CI stack (compose.yml) from scratch. The release image
# must exist as $AUTH_IMAGE (default maintainerd-auth:ci):
#   docker build -t maintainerd-auth:ci . && tests/load/stack/up.sh
# Then .run/seed.env holds the k6 variables, .run/admin.token the admin bearer.
# Tear down with: docker compose -f tests/load/stack/compose.yml down -v
set -euo pipefail
cd "$(dirname "$0")"
docker compose down -v --remove-orphans >/dev/null 2>&1 || true
rm -rf .run
./gen-secrets.sh
# k6 (uid 12345) and ZAP (uid 1000) write their reports into bind mounts.
mkdir -p .run/results .run/zap && chmod 777 .run/results .run/zap
docker compose up -d --wait --wait-timeout 300 postgres redis auth edge
docker compose run --rm seed
