"""ZAP gate for the nightly DAST job (TST-024 cases 1-2).

Reads every ZAP JSON report given and fails (exit 1) on any High or Medium
alert, at any confidence except "False Positive", that is neither
- a documented false positive in rules.tsv, in the zap-baseline format: a rule
  `<id>\t<IGNORE|INFO|WARN|FAIL>\t(<reason>)`, IGNORE dropping it everywhere,
  or `<id>\tOUTOFSCOPE\t<url regex>` dropping it on matching URLs only, with
  its reason on the comment line directly above (ZAP reads the rest of an
  OUTOFSCOPE line as the regex); nor
- listed in known-alerts.tsv: a real finding with the backlog ticket that
  fixes it, `<id>\t<site>\t<ticket>\t(<what>)` (site: the origin, as ZAP
  reports it), the way the conformance
  nightly lists known OP gaps in expected-failures.json. The fix deletes the
  line; a line that no longer matches is reported so it can be deleted.

Writes findings.json (every Medium/High alert, with why it passed, if it did)
and findings.md (the gate's verdict) to the output directory.

  python3 gate.py <rules.tsv> <known-alerts.tsv> <outdir> <report.json>...
"""

import json
import os
import re
import sys

RISK = {"3": "High", "2": "Medium"}


def ignored_rules(path):
    """Returns ({rule: reason} for IGNORE, {rule: [(regex, reason)]} for OUTOFSCOPE)."""
    ignored, scoped, previous = {}, {}, ""
    with open(path) as f:
        for n, line in enumerate(f, 1):
            line = line.rstrip("\n")
            if not line.strip() or line.startswith("#"):
                previous = line
                continue
            cols = line.split("\t")
            if len(cols) < 3 or not cols[2].strip("() "):
                raise SystemExit(f"{path}:{n}: every rule needs a reason (or, for OUTOFSCOPE, a URL regex)")
            if cols[1] == "OUTOFSCOPE":
                reason = previous.lstrip("# ").strip()
                if not previous.startswith("#") or not reason:
                    raise SystemExit(f"{path}:{n}: an OUTOFSCOPE line needs its reason on the comment line above")
                for rule in cols[0].split(","):
                    scoped.setdefault(rule, []).append((re.compile("\t".join(cols[2:])), reason))
            elif cols[1] == "IGNORE":
                ignored[cols[0]] = cols[2].strip("()")
            previous = line
    return ignored, scoped


def known_alerts(path):
    out = {}
    with open(path) as f:
        for n, line in enumerate(f, 1):
            if not line.strip() or line.startswith("#"):
                continue
            cols = line.rstrip("\n").split("\t")
            if len(cols) < 4 or not cols[2].strip() or not cols[3].strip("() "):
                raise SystemExit(f"{path}:{n}: needs <rule id>, <site>, <ticket> and (<what>)")
            out[(cols[0], cols[1])] = cols[2]
    return out


def main(rules_path, known_path, outdir, reports):
    ignored, scoped = ignored_rules(rules_path)
    known = known_alerts(known_path)
    findings = []
    for report in reports:
        with open(report) as f:
            data = json.load(f)
        scan = os.path.basename(report).removesuffix(".json")
        for site in data.get("site", []):
            for a in site.get("alerts", []):
                if a.get("riskcode") not in RISK or a.get("confidence") == "0":
                    continue
                rule = a.get("alertRef") or a["pluginid"]
                instances = a.get("instances") or [{}]
                oos = scoped.get(rule, []) + scoped.get(a["pluginid"], [])
                kept = [i for i in instances if not any(rx.match(i.get("uri", "")) for rx, _ in oos)]
                findings.append({
                    "scan": scan, "site": site.get("@name"), "rule": rule, "pluginid": a["pluginid"],
                    "name": a.get("name") or a.get("alert"), "risk": RISK[a["riskcode"]],
                    "count": len(kept) if oos else int(a.get("count") or len(instances)),
                    "example": (kept or instances)[0].get("uri", ""),
                    "ignored": ignored.get(rule) or ignored.get(a["pluginid"])
                    or (None if kept else "; ".join(sorted({r for _, r in oos}))),
                    "ticket": known.get((rule, site.get("@name"))) or known.get((a["pluginid"], site.get("@name"))),
                })
    new = [f for f in findings if not f["ignored"] and not f["ticket"]]
    seen = {(f["rule"], f["site"]) for f in findings} | {(f["pluginid"], f["site"]) for f in findings}
    stale = sorted(k for k in known if k not in seen)
    os.makedirs(outdir, exist_ok=True)
    with open(os.path.join(outdir, "findings.json"), "w") as f:
        json.dump(findings, f, indent=2)
    tracked = [f for f in findings if f["ticket"] and not f["ignored"]]
    lines = [f"ZAP: {len(new)} new High/Medium alert(s); {len(tracked)} known (.zap/known-alerts.tsv), "
             f"{sum(1 for f in findings if f['ignored'])} documented false positive(s) (.zap/rules.tsv).", ""]
    for title, rows in (("New (fail the job)", new), ("Known, tracked by a ticket", tracked)):
        if rows:
            lines += [f"**{title}**", "", "| Scan | Risk | Rule | Alert | Instances | Ticket | Example |",
                      "|---|---|---|---|---|---|---|"]
            lines += [f"| {f['scan']} | {f['risk']} | {f['rule']} | {f['name']} | {f['count']} | "
                      f"{f['ticket'] or ''} | `{f['example']}` |" for f in rows]
            lines.append("")
    if stale:
        lines.append("known-alerts.tsv lines that no longer match an alert (delete them if the fix landed): "
                     + ", ".join(f"{r} in {s}" for r, s in stale))
    with open(os.path.join(outdir, "findings.md"), "w") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))
    return 1 if new else 0


if __name__ == "__main__":
    if len(sys.argv) < 5:
        raise SystemExit(__doc__)
    sys.exit(main(sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]))
