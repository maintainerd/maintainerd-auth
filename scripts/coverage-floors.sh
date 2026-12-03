#!/usr/bin/env bash
# Per-package unit-coverage gate (TST-023 case 1).
#
#   scripts/coverage-floors.sh <coverprofile> [floors-file]
#
# Computes statement coverage per package from a Go cover profile (each
# package's own tests, as `go test ./... -coverprofile` records it) and fails
# when a package listed in the floors file is below its floor, or is missing
# from the profile. Floors are the measured value minus a one-point tolerance
# for paths that run nondeterministically; raise a floor in the same PR that
# raises the coverage (ratchet), never lower one without a reason in review.
set -euo pipefail

profile=${1:?usage: coverage-floors.sh <coverprofile> [floors-file]}
floors=${2:-.github/coverage-floors.txt}
module=$(go list -m)

measured=$(awk -v mod="$module/" 'NR > 1 {
	split($1, loc, ":"); pkg = loc[1]; sub(/\/[^\/]*$/, "", pkg); sub("^" mod, "", pkg)
	n[pkg] += $2; if ($3 > 0) c[pkg] += $2
} END { for (p in n) printf "%s %.1f\n", p, n[p] ? 100 * c[p] / n[p] : 0 }' "$profile" | sort)

fail=0
while read -r pkg floor; do
	case "$pkg" in "" | \#*) continue ;; esac
	got=$(awk -v p="$pkg" '$1 == p { print $2 }' <<<"$measured")
	if [ -z "$got" ]; then
		echo "::error::$pkg has a coverage floor but is not in the profile"
		fail=1
	elif awk -v g="$got" -v f="$floor" 'BEGIN { exit !(g < f) }'; then
		echo "::error::$pkg coverage ${got}% is below its ${floor}% floor"
		fail=1
	else
		printf '%-45s %6s%%  (floor %s%%)\n' "$pkg" "$got" "$floor"
	fi
done <"$floors"
exit $fail
