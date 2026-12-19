#!/usr/bin/env bash
# Opens, or comments on, one GitHub issue when a nightly DAST/load job regresses
# (TST-024, TST-026), as the conformance nightly does (TST-016 case 9). The
# baseline is the same artifact of the latest earlier completed run of this
# workflow on main; with none, every failure counts as new.
#   report-regression.sh <issue title> <artifact> <current dir> <compare cmd...>
# The compare command gets <prev dir|-> <current> <run url> <prev run url|-> appended
# and prints the issue body, or nothing.
# FAIL_ON_REGRESSION=1 also fails the step on a regression (the scale job, TST-030,
# gates on it); REPORT_ISSUE=0 prints it without touching issues (a run off main).
set -euo pipefail
title="$1" artifact="$2" current="$3"; shift 3
: "${GITHUB_REPOSITORY:?}" "${GITHUB_RUN_ID:?}" "${RUN_URL:?}" "${WORKFLOW_FILE:?}"
prev="" prev_dir="-" prev_url="-"
for id in $(gh run list -R "$GITHUB_REPOSITORY" --workflow "$WORKFLOW_FILE" --branch main --status completed \
  --limit 10 --json databaseId -q '.[].databaseId'); do
  [ "$id" = "$GITHUB_RUN_ID" ] && continue
  if gh run download "$id" -R "$GITHUB_REPOSITORY" -n "$artifact" -D "prev-$artifact" >/dev/null 2>&1; then
    prev=$id; prev_dir="prev-$artifact"; prev_url="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$id"; break
  fi
done
[ -n "$prev" ] || echo "no earlier $artifact on main; every failure counts as new"
"$@" "$prev_dir" "$current" "$RUN_URL" "$prev_url" > regressions.md
if [ ! -s regressions.md ]; then echo "no regression against ${prev:-an empty baseline}"; exit 0; fi
cat regressions.md
if [ "${REPORT_ISSUE:-1}" = 0 ]; then [ -z "${FAIL_ON_REGRESSION:-}" ] || exit 1; exit 0; fi
issue=$(gh issue list -R "$GITHUB_REPOSITORY" --state open --search "\"$title\" in:title" --json number,title \
  -q "map(select(.title == \"$title\")) | .[0].number // empty")
if [ -n "$issue" ]; then
  gh issue comment "$issue" -R "$GITHUB_REPOSITORY" --body-file regressions.md
else
  gh issue create -R "$GITHUB_REPOSITORY" --title "$title" --body-file regressions.md
fi
[ -z "${FAIL_ON_REGRESSION:-}" ] || exit 1
