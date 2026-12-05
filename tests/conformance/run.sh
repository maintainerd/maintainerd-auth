#!/usr/bin/env bash
# One conformance run from scratch (`make conformance`, the nightly job):
# fresh job CA and secrets, a fresh stack, the plans in plans.json, then the
# stack is torn down. Results land in tests/conformance/results/.
#   CONFORMANCE_PLANS="oidcc-basic oidcc-config"  run only these plan labels
#   CONFORMANCE_KEEP=1                            leave the stack up afterwards
set -euo pipefail
cd "$(dirname "$0")"

compose() { docker compose "$@"; }
cleanup() { [ "${CONFORMANCE_KEEP:-0}" = 1 ] || compose down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT

compose down -v --remove-orphans >/dev/null 2>&1 || true
rm -rf .run results && mkdir -p results
./gen-secrets.sh
compose build auth runner
compose up -d --wait postgres redis mongodb
compose up -d auth server nginx

args=()
for p in ${CONFORMANCE_PLANS:-}; do args+=(--plan "$p"); done
status=0
compose run --rm runner "${args[@]}" || status=$?
compose logs --no-color auth server > results/stack.log 2>&1 || true
exit $status
