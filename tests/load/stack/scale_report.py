"""The scale job's report and its regression check (TST-030).

  scale_report.py build   <results dir>
      Reads the k6 summaries, pdp_ghz.log, purge.json, sizes.json and seed.env that
      scale-run.sh left in <results dir>; writes report.json (the numbers, the
      baseline of the next run) and report.md (the job summary).

  scale_report.py compare <prev dir|-> <results dir> <run url> <prev run url|->
      Writes compare.md (this run against the previous one, every metric) and
      prints Markdown for the regression issue, or nothing, when a metric got worse
      beyond its tolerance. With no previous report, or one of another SCALE, nothing
      is compared. Same calling convention as tests/load/stack/regressions.py, for
      report-regression.sh.

A metric regresses when it is worse by more than `pct` percent AND by more than
`floor` in its own unit (so a 1 ms wobble on a 3 ms p95 is not a regression).
"""

import json
import os
import re
import sys

# key -> (label, unit, direction, pct tolerance, absolute floor). direction: -1 lower is better, +1 higher.
TOLERANCE = {
    "ms": (-1, 25, 5),       # a p95 may grow 25 % and 5 ms
    "s": (-1, 50, 5),        # the purge may take 50 % and 5 s longer
    "bytes": (-1, 10, 64 << 20),  # a table or index may grow 10 % and 64 MiB
    "ratio": (+1, 5, 0.05),  # the HOT ratio may fall 5 points (pct is of points here, see worse())
}

K6_P95 = [  # (key, label, summary file, metric)
    ("login_p95_ms", "Password login p95", "auth_load", "http_req_duration{name:login}"),
    ("user_list_p95_ms", "User list (first keyset page) p95", "auth_load", "http_req_duration{name:user_list}"),
    ("auth_events_list_p95_ms", "Auth-events list p95", "auth_load", "http_req_duration{name:auth_events_list}"),
    ("search_rare_p95_ms", "Admin search, rare term p95", "auth_load", "http_req_duration{name:search_rare}"),
    ("search_common_p95_ms", "Admin search, common term p95", "auth_load", "http_req_duration{name:search_common}"),
    ("user_deep_page_p95_ms", "Deep keyset page p95", "auth_load", "http_req_duration{name:user_deep_page}"),
    ("refresh_p95_ms", "Refresh-token rotation p95", "oauth_load", "http_req_duration{name:refresh}"),
    ("refresh_burst_p95_ms", "Refresh burst (every chain at once) p95", "oauth_load", "http_req_duration{name:refresh_burst}"),
    ("client_credentials_p95_ms", "client_credentials p95", "oauth_load", "http_req_duration{name:client_credentials}"),
    ("authorize_p95_ms", "OAuth /authorize p95", "oauth_code_introspect_load", "http_req_duration{name:authorize}"),
    ("code_token_p95_ms", "Code exchange p95", "oauth_code_introspect_load", "http_req_duration{name:code_token}"),
    ("introspect_p95_ms", "Introspect p95", "oauth_code_introspect_load", "http_req_duration{name:introspect}"),
    ("userinfo_p95_ms", "Userinfo p95", "oauth_code_introspect_load", "http_req_duration{name:userinfo}"),
]


def load(path):
    if not os.path.exists(path):
        return None
    with open(path) as f:
        return json.load(f)


def build(results):
    seed = {}
    if os.path.exists(f"{results}/seed.env"):
        with open(f"{results}/seed.env") as f:
            seed = dict(line.strip().split("=", 1) for line in f if "=" in line)
    metrics, crossed = {}, []
    for key, label, script, name in K6_P95:
        summary = load(f"{results}/{script}.json")
        m = ((summary or {}).get("metrics") or {}).get(name)
        if m and "p(95)" in m:
            metrics[key] = {"label": label, "unit": "ms", "value": round(m["p(95)"], 2)}
    for script in ("auth_load", "oauth_load", "oauth_code_introspect_load"):
        for name, m in (((load(f"{results}/{script}.json") or {}).get("metrics")) or {}).items():
            for expr, failed in (m.get("thresholds") or {}).items():
                if failed:
                    crossed.append(f"{script}: `{name}` `{expr}`")
    if os.path.exists(f"{results}/pdp_ghz.log"):
        with open(f"{results}/pdp_ghz.log") as f:
            hit = re.search(r"p95 (\d+) us", f.read())
        if hit:
            metrics["pdp_authorize_p95_ms"] = {"label": "PDP Authorize (gRPC) p95", "unit": "ms", "value": round(int(hit.group(1)) / 1000, 3)}
    purge = load(f"{results}/purge.json")
    if purge:
        metrics["purge_seconds"] = {"label": f"Refresh-token purge ({purge['deleted']:,} rows)", "unit": "s", "value": purge["seconds"]}
    sizes = load(f"{results}/sizes.json") or {}
    for table, t in (sizes.get("tables") or {}).items():
        metrics[f"size_{table}_table"] = {"label": f"{table} table", "unit": "bytes", "value": t["table_bytes"]}
        metrics[f"size_{table}_indexes"] = {"label": f"{table} indexes", "unit": "bytes", "value": t["index_bytes"]}
    hot = sizes.get("users_hot") or {}
    if hot.get("updates"):
        metrics["users_hot_ratio"] = {"label": f"HOT-update ratio on users ({hot['updates']:,} updates)", "unit": "ratio",
                                      "value": round(hot["hot_updates"] / hot["updates"], 4)}
    report = {"scale": int(seed.get("SCALE", 0)), "other_users": int(seed.get("OTHER_USERS", 0)),
              "tokens_per_user": int(seed.get("TOKENS_PER_USER", 0)), "sessions_per_user": int(seed.get("SESSIONS_PER_USER", 0)),
              "events_per_user": int(seed.get("EVENTS_PER_USER", 0)), "seed_seconds": int(seed.get("SEED_SECONDS", 0)),
              "purge": purge, "metrics": metrics, "thresholds_crossed": crossed,
              "indexes": sizes.get("indexes"), "event_partitions": sizes.get("event_partitions"),
              "database_bytes": sizes.get("database_bytes")}
    with open(f"{results}/report.json", "w") as f:
        json.dump(report, f, indent=2)
    with open(f"{results}/report.md", "w") as f:
        f.write(markdown(report))


def fmt(unit, v):
    if unit == "bytes":
        return f"{v / (1 << 30):.2f} GiB" if v >= 1 << 30 else f"{v / (1 << 20):.1f} MiB"
    if unit == "ratio":
        return f"{v * 100:.1f} %"
    return f"{v:g} {unit}"


def markdown(r):
    m = r["metrics"]
    out = [f"## Scale run: {r['scale']:,} users + {r['other_users']:,} in a second tenant\n",
           f"{r['tokens_per_user']} refresh tokens, {r['sessions_per_user']} sessions and {r['events_per_user']} auth events per user "
           f"(seeded in {r['seed_seconds']:,} s). Database {fmt('bytes', r['database_bytes'] or 0)}.\n",
           "| Latency (10x the smoke rate) | p95 |\n|---|---|"]
    out += [f"| {v['label']} | {fmt(v['unit'], v['value'])} |" for v in m.values() if v["unit"] == "ms"]
    out += ["\n| Purge and updates | Value |\n|---|---|"]
    out += [f"| {v['label']} | {fmt(v['unit'], v['value'])} |" for v in m.values() if v["unit"] in ("s", "ratio")]
    out += ["\n| Table | Heap | Indexes |\n|---|---|---|"]
    for k, v in m.items():
        if k.endswith("_table"):
            name = k[5:-6]
            idx = m[f"size_{name}_indexes"]["value"]
            out.append(f"| {name} | {fmt('bytes', v['value'])} | {fmt('bytes', idx)} |")
    if r.get("indexes"):
        out += ["\n| Largest indexes | Size |\n|---|---|"]
        out += [f"| `{i['name']}` ({i['table']}) | {fmt('bytes', i['bytes'])} |" for i in r["indexes"]]
    if r.get("event_partitions"):
        out += ["\n| auth_events partition | Rows |\n|---|---|"]
        out += [f"| {p['name']} | {p['rows']:,} |" for p in r["event_partitions"]]
    if r["thresholds_crossed"]:
        out += ["\nCrossed k6 thresholds:\n"] + [f"- {c}" for c in r["thresholds_crossed"]]
    return "\n".join(out) + "\n"


def worse(unit, prev, cur):
    """True when cur is worse than prev beyond the tolerance of its unit."""
    direction, pct, floor = TOLERANCE[unit]
    delta = (cur - prev) * -direction  # positive = worse
    if unit == "ratio":
        return delta > floor
    return delta > floor and delta > abs(prev) * pct / 100


def compare(prev_dir, results, run_url, prev_url):
    cur = load(f"{results}/report.json")
    prev = None if prev_dir == "-" else load(f"{prev_dir}/report.json")
    if not cur or not prev:
        return
    if prev["scale"] != cur["scale"] or prev["tokens_per_user"] != cur["tokens_per_user"]:
        with open(f"{results}/compare.md", "w") as f:
            f.write(f"Not compared: the previous run used SCALE={prev['scale']:,}, this one {cur['scale']:,}.\n")
        return
    rows, regressions = ["| Metric | Previous | This run | Change |", "|---|---|---|---|"], []
    for key, v in cur["metrics"].items():
        p = prev["metrics"].get(key)
        if not p:
            continue
        bad = worse(v["unit"], p["value"], v["value"])
        change = f"{(v['value'] - p['value']) / p['value'] * 100:+.0f} %" if p["value"] else "n/a"
        rows.append(f"| {v['label']} | {fmt(v['unit'], p['value'])} | {fmt(v['unit'], v['value'])} | {change}{' **REGRESSION**' if bad else ''} |")
        if bad:
            regressions.append(f"- {v['label']}: {fmt(v['unit'], p['value'])} -> {fmt(v['unit'], v['value'])}")
    with open(f"{results}/compare.md", "w") as f:
        f.write("\n".join(rows) + "\n")
    if regressions:
        since = f"[the previous run]({prev_url})" if prev_url != "-" else "the previous run"
        print(f"[This scale run]({run_url}) is worse than {since} beyond the tolerance "
              "(p95 +25 % and 5 ms, purge +50 % and 5 s, size +10 % and 64 MiB, HOT ratio -5 points):\n")
        print("\n".join(regressions))
        print("\nReport: the `scale-report` artifact of the run (TST-030).")


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "build":
        build(sys.argv[2])
    elif len(sys.argv) == 6 and sys.argv[1] == "compare":
        compare(*sys.argv[2:])
    else:
        raise SystemExit(__doc__)
