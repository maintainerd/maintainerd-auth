# Dynamic application security testing (ZAP)

The running system is scanned every night by [OWASP ZAP](https://www.zaproxy.org/) in the **ZAP (baseline + API scan)** job of `.github/workflows/dast.yml` (TST-024 cases 1–2). Static analysis (CodeQL, Semgrep, gosec, golangci-lint) is in `security.yml` and `ci.yml`.

## What runs

The job builds the release image from the commit and starts the CI stack inside the job (`tests/load/stack/up.sh`; see [load testing §7](load-testing.md#7-nightly-smoke-ci-stack)): production mode behind a TLS edge, Postgres over TLS, Redis, seeded through the real API with generated credentials. Then `.zap/scan.sh` runs, in the pinned `zaproxy/zap-stable` image on the stack network:

| Scan | Target | Kind |
|---|---|---|
| `baseline-console` | `https://console.stack.test/` | spider (2 min) + passive rules |
| `baseline-identity` | `https://identity.stack.test/` | spider (2 min) + passive rules |
| `api-auth_8080` | control plane, `http://auth:8080/api/v1` | OpenAPI import + passive + active |
| `api-api.stack.test` | data plane through the edge, `https://api.stack.test` | OpenAPI import + passive + active |
| `api-auth_8082` | management port (`/health`, `/metrics`) | OpenAPI import + passive + active |

`docs/openapi.yaml` lists both API planes; `.zap/openapi_planes.py` splits it into one document per origin, because ZAP sends every operation of a document to one target. Every API-scan request carries the seeded admin's access token (acr=2, valid 60 minutes) in `Authorization` (`ZAP_AUTH_HEADER_VALUE`); endpoints that need no auth ignore it. Each active scan is capped at `ZAP_API_MINUTES` (20) minutes.

The active scan sends real writes with an administrator's token to a throwaway stack: it may delete or change what it created, revoke its own session, or trip rate limits, so later requests can answer 401 or 429. That is expected and not an alert.

## The gate

`.zap/gate.py` reads every JSON report and fails the job on any **High** or **Medium** alert (except ZAP's own "False Positive" confidence) that is in neither of two files:

- `.zap/rules.tsv`, the zap-baseline format: only **documented false positives** are there. `<rule id>\t<IGNORE|INFO|WARN|FAIL>\t(<reason>)` sets a rule's level everywhere (a Low-risk false positive stays visible as `INFO`); `<rule id>\tOUTOFSCOPE\t<url regex>` drops it on matching URLs only, with the reason on the comment line directly above, because ZAP reads the rest of the line as the regex. The gate refuses a line without its reason;
- `.zap/known-alerts.tsv`, `<rule id>\t<site>\t<ticket>\t(<what>)`: **real findings** with the backlog ticket that fixes them, as `tests/conformance/expected-failures.json` lists known OP gaps. They are reported in every run; the fix deletes the line, and the gate names lines that no longer match.

Low and informational alerts are reported, not gated. `findings.md` (also in the job summary) lists new and known alerts; `findings.json` lists every Medium/High alert and why it passed, if it did.

## Reports and regressions

The HTML, JSON and Markdown report of every scan, `findings.*` and the stack log are uploaded as the `zap-reports` artifact (30 days). On `main`, an alert that the previous run did not have opens or comments on the issue **Nightly ZAP regression** (`.zap/regressions.py`, `tests/load/stack/report-regression.sh`), as the conformance nightly does.

## Running it locally

```bash
docker build -t maintainerd-auth:ci .
tests/load/stack/up.sh
ZAP_API_MINUTES=10 .zap/scan.sh            # reports in tests/load/stack/.run/zap/
docker compose -f tests/load/stack/compose.yml down -v
```
