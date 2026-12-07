"""Lists the load-smoke steps that fail now and passed in an earlier nightly
run (TST-026 case 9), with each failing k6 threshold. Reads smoke.sh's
summary.md and the k6 summary exports in each results directory. Prints
Markdown for the regression issue, or nothing. A missing earlier directory
counts as a clean run.

  python3 regressions.py <prev results dir|-> <results dir> <run url> <prev run url>
"""

import glob
import json
import os
import sys


def steps(results):
    path = os.path.join(results, "summary.md")
    if results == "-" or not os.path.exists(path):
        return {}
    out = {}
    with open(path) as f:
        for line in f:
            cols = [c.strip() for c in line.strip().strip("|").split("|")]
            if len(cols) == 2 and cols[1] in ("pass", "**FAIL**"):
                out[cols[0]] = cols[1] == "pass"
    return out


def crossed(results):
    """'script: metric expr (observed)' for every crossed threshold."""
    out = []
    for path in sorted(glob.glob(os.path.join(results, "*.json"))):
        with open(path) as f:
            metrics = json.load(f).get("metrics", {})
        for name, m in metrics.items():
            for expr, failed in (m.get("thresholds") or {}).items():
                if failed:
                    seen = {k: round(v, 2) for k, v in m.items() if k in ("p(95)", "p(99)", "rate", "value")}
                    out.append(f"{os.path.basename(path)[:-5]}: `{name}` `{expr}` (observed {seen})")
    return out


def main(prev_dir, cur_dir, run_url, prev_url):
    prev, cur = steps(prev_dir), steps(cur_dir)
    new = [s for s, ok in cur.items() if not ok and prev.get(s, True)]
    if not new:
        return
    since = f"[the previous run]({prev_url})" if prev_url != "-" else "the previous run"
    print(f"[This nightly load smoke]({run_url}) fails steps that passed in {since}:\n")
    print("\n".join(f"- {s}" for s in new))
    details = crossed(cur_dir)
    if details:
        print("\nCrossed thresholds:\n")
        print("\n".join(f"- {d}" for d in details))
    print("\nSummaries: the `k6-summary` artifact of the run (TST-026).")


if __name__ == "__main__":
    if len(sys.argv) != 5:
        raise SystemExit(__doc__)
    main(*sys.argv[1:])
