#!/usr/bin/env bash
# Runs one k6 script against the seeded CI stack (up.sh) in the pinned k6
# container, with every variable from .run/seed.env, and writes its summary to
# .run/results/<script>.json. Extra arguments go to `k6 run`.
#   tests/load/stack/k6.sh oauth_load.js -e SCENARIO=smoke
set -euo pipefail
cd "$(dirname "$0")"
script="$1"; shift
args=()
while IFS='=' read -r k v; do args+=(-e "$k=$v"); done < .run/seed.env
docker compose run --rm -T k6 run --quiet "${args[@]}" \
  --summary-export "/results/${script%.js}.json" "$@" "/load/$script"
