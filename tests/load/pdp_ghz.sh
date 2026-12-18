#!/usr/bin/env bash
# gRPC PDP load test (TST-026 case 6): AuthorizationService/Authorize with a
# realistic policy set — 50 policies x 20 statements attached to one service —
# must answer p95 < 5 ms (GHZ_P95_MS overrides). Needs curl, jq, grpcurl and ghz.
#
#   INTERNAL=https://console-api.auth.maintainerd.local \
#   ADMIN_TOKEN=<stepped-up management bearer of the tenant> \
#   SERVICE_UUID=<the service whose policy set is evaluated> \
#   SERVICE_TOKEN=<client_credentials token of that service's client> \
#   GRPC_ADDR=localhost:9090 [GRPC_TLS_ARGS="--cacert ca.pem --cert core.pem --key core.key"] \
#   tests/load/pdp_ghz.sh
set -euo pipefail
: "${INTERNAL:?}" "${ADMIN_TOKEN:?}" "${SERVICE_UUID:?}" "${SERVICE_TOKEN:?}" "${GRPC_ADDR:?}"
here="$(cd "$(dirname "$0")" && pwd)"
api() { curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' "$@"; }

# 1. The policy set: 50 documents of 20 statements each; the last statement of
#    the last document is the one allow the benchmark request matches, so the
#    evaluator walks the whole set. An admin may only grant permissions it holds
#    (anti-escalation), so every statement uses one held permission, $ACTION,
#    and the statements differ by resource.
ACTION="${PDP_ACTION:-service:read}"
run="pdp-load-$(date +%s)"
for d in $(seq 1 50); do
  stmts=$(jq -cn --argjson d "$d" --arg a "$ACTION" '[range(1;21) | {effect: "allow", action: [$a], resource: ["auth:load/\($d)/\(.)"]}]')
  if [ "$d" = 50 ]; then
    stmts=$(jq -c --arg a "$ACTION" '.[19] = {effect: "allow", action: [$a], resource: ["auth:load/target"]}' <<<"$stmts")
  fi
  body=$(jq -cn --arg name "$run-$d" --argjson s "$stmts" '{name: $name, version: "v1", status: "active", document: {version: "v1", statement: $s}}')
  policy=$(api -X POST "$INTERNAL/api/v1/policies/" -d "$body" | jq -r '.data.policy_id')
  api -X POST "$INTERNAL/api/v1/services/$SERVICE_UUID/policies/$policy" -d '{}' >/dev/null
done

# 2. The request must be ALLOWED (ghz only sees status codes, and a deny is OK too).
# shellcheck disable=SC2086
allowed=$(grpcurl ${GRPC_TLS_ARGS:--plaintext} -import-path "$here/../../proto" -proto maintainerd/auth/v1/authorization.proto \
  -H "authorization: Bearer $SERVICE_TOKEN" -d "{\"action\":\"$ACTION\",\"resource\":\"auth:load/target\"}" \
  "$GRPC_ADDR" maintainerd.auth.v1.AuthorizationService/Authorize | jq -r '.allowed')
[ "$allowed" = true ] || { echo "FAIL: the benchmark request is not allowed by the seeded policy set"; exit 1; }

# 3. The benchmark: 30 s at 200 rps (GHZ_RPS, GHZ_DURATION override). The
#    service's decision budget (GRPC_RATE_LIMIT_PER_MINUTE, default 600, or
#    PDP_RATE_LIMIT_PER_MINUTE) is shared by every replica, so raise it above
#    the rate for a benchmark; the nightly smoke stays under the default.
out=$(mktemp)
# shellcheck disable=SC2086
ghz ${GRPC_TLS_ARGS:---insecure} \
  --proto "$here/../../proto/maintainerd/auth/v1/authorization.proto" --import-paths "$here/../../proto" \
  --call maintainerd.auth.v1.AuthorizationService/Authorize \
  -d "{\"action\":\"$ACTION\",\"resource\":\"auth:load/target\"}" \
  --metadata "{\"authorization\":\"Bearer $SERVICE_TOKEN\"}" \
  --rps "${GHZ_RPS:-200}" --duration "${GHZ_DURATION:-30s}" --format json "$GRPC_ADDR" >"$out"

errors=$(jq '[.statusCodeDistribution | to_entries[] | select(.key != "OK") | .value] | add // 0' "$out")
p95_ns=$(jq '.latencyDistribution[] | select(.percentage == 95) | .latency' "$out")
max_ms="${GHZ_P95_MS:-5}"
echo "p95 $((p95_ns / 1000)) us, non-OK responses: $errors"
[ "$errors" = 0 ] || { echo "FAIL: some Authorize calls did not answer OK"; exit 1; }
[ "$p95_ns" -lt $((max_ms * 1000000)) ] || { echo "FAIL: p95 >= $max_ms ms"; exit 1; }
echo PASS
