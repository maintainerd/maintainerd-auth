#!/usr/bin/env bash
# The nightly ZAP scans (TST-024 cases 1-2) against the seeded CI stack
# (tests/load/stack/up.sh), in the pinned ZAP container on the stack network:
#   1. baseline (spider + passive rules) of the console and identity origins;
#   2. API scan (passive + active) of each origin docs/openapi.yaml lists. The
#      control plane goes first, as the seeded admin (acr=2); the management
#      port needs no token; the data plane goes last, as a dedicated user, since
#      its self-service routes (logout, session and account changes) end the
#      scanning session part-way;
#   3. gate.py: fail on any High/Medium alert that is neither a documented false
#      positive (rules.tsv) nor a known finding with its ticket (known-alerts.tsv).
# Reports (HTML, JSON, Markdown) land in tests/load/stack/.run/zap/.
#   ZAP_API_MINUTES=20  cap on each active scan
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cd "$here/../tests/load/stack" || exit 1
wrk=.run/zap
cp "$here/rules.tsv" "$wrk/rules.tsv"
status=0
# zap-*.py exit 1/2 for FAIL/WARN rules, which -I and the gate replace; 3 is a scan error.
zap() {
  docker compose run --rm -T "$@"
  local rc=$?
  [ "$rc" -le 2 ] || { echo "::error::ZAP exited $rc: $*"; status=1; }
}

for host in console identity; do
  zap zap zap-baseline.py -t "https://$host.stack.test/" -c rules.tsv -I -m 2 \
    -J "baseline-$host.json" -r "baseline-$host.html" -w "baseline-$host.md"
done

docker compose run --rm -T --entrypoint python3 zap /zap/rules/openapi_planes.py /zap/openapi.yaml /zap/wrk/openapi \
  http://localhost:8080=http://auth:8080 http://localhost:8081=https://api.stack.test \
  http://localhost:8082=http://auth:8082 || exit 1

mins="${ZAP_API_MINUTES:-20}"
api_scan() { # <spec name> <bearer file or ->
  local auth=()
  [ "$2" = - ] || auth=(-e "ZAP_AUTH_HEADER_VALUE=Bearer $(cat "$2")")
  zap "${auth[@]}" zap zap-api-scan.py -t "/zap/wrk/openapi/$1.json" -f openapi -c rules.tsv -I \
    -J "api-$1.json" -r "api-$1.html" -w "api-$1.md" \
    -z "-config scanner.maxScanDurationInMins=$mins -config scanner.maxRuleDurationInMins=5"
}
api_scan auth_8080 .run/admin.token
api_scan auth_8082 -
api_scan api.stack.test .run/user.token

python3 -I "$here/gate.py" "$here/rules.tsv" "$here/known-alerts.tsv" "$wrk" "$wrk"/baseline-*.json "$wrk"/api-*.json || status=1
exit $status
