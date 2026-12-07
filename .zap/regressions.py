"""Lists the ZAP alerts that are new since an earlier nightly run (TST-024).

An alert is a (scan, rule) pair from gate.py's findings.json that the gate did
not ignore. Prints Markdown for the regression issue, or nothing when no alert
is new. A missing earlier directory counts as a clean run.

  python3 regressions.py <prev reports dir|-> <reports dir> <run url> <prev run url|->
"""

import json
import os
import sys


def failing(reports):
    path = os.path.join(reports, "findings.json")
    if reports == "-" or not os.path.exists(path):
        return {}
    with open(path) as f:
        return {(a["scan"], a["rule"]): a for a in json.load(f) if not a["ignored"] and not a.get("ticket")}


def main(prev_dir, cur_dir, run_url, prev_url):
    prev, cur = failing(prev_dir), failing(cur_dir)
    new = [a for k, a in sorted(cur.items()) if k not in prev]
    if not new:
        return
    since = f"[the previous run]({prev_url})" if prev_url != "-" else "the previous run"
    print(f"[This nightly DAST run]({run_url}) has {len(new)} High/Medium ZAP alert(s) "
          f"that {since} did not have, and neither `.zap/rules.tsv` nor `.zap/known-alerts.tsv` covers:\n")
    print("| Scan | Risk | Rule | Alert | Instances | Example |\n|---|---|---|---|---|---|")
    for a in new:
        print(f"| {a['scan']} | {a['risk']} | {a['rule']} | {a['name']} | {a['count']} | `{a['example']}` |")
    print("\nFix the cause; or file a backlog ticket and list the alert with it in `.zap/known-alerts.tsv`; "
          "or, for a confirmed false positive, add an IGNORE line with its reason to `.zap/rules.tsv` "
          "(docs/operations/dast.md). Reports: the `zap-reports` artifact of the run.")


if __name__ == "__main__":
    if len(sys.argv) != 5:
        raise SystemExit(__doc__)
    main(*sys.argv[1:])
