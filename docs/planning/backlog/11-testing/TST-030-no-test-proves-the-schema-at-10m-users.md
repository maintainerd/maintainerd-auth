# TST-030: No test proves the schema and hot paths at 10M users; load tests run on a small seeded database

| Field | Value |
|---|---|
| Status | 🟨 Partial (job, seed and report delivered; measured at 100k and 1M users on a 4 vCPU VM; the hosted runner meets every target at 1M since 2026-12-25; 10M does not fit a standard runner and was not run) |
| Type | Test gap · Scalability |
| Severity | Medium |
| Confidence | Confirmed (load suite read) |
| Mode | Both |
| Component | `tests/load/`, `tests/load/stack/seed.py`, `.github/workflows/dast.yml` |
| Standard | Capacity testing at production-like data volume |
| Found | 10M-user scale review 2026-12-09 |

## Summary
The nightly k6/ghz smoke (TST-026) seeds a handful of users and clients. Query plans, index sizes, vacuum behaviour and purge times only show their real cost once tables are large. Nothing has ever run against 10M users.

## Recommended fix
A scale job, on demand or weekly, on a larger runner or a cloud VM. Not on contributors' laptops.
1. Bulk-seed one tenant with 10M users and default profiles. Seed a second tenant with 100k users. Use `COPY` or `generate_series` directly in Postgres; the API is too slow for this.
2. Seed about 200M `oauth_refresh_tokens` rows spread over 7 days, plus 50M sessions and 6 months of `auth_events`.
3. Run the existing k6/ghz scenarios at 10× the smoke rate. Then record:
   - p95 latency for login, refresh, introspect and `Authorize`;
   - admin search and deep-page latency;
   - purge duration;
   - table and index sizes;
   - the HOT update ratio on `users`.
4. Commit the numbers to `docs/operations/load-testing.md`. Fail the job on regression against the last run.

## Acceptance criteria
- One committed report with the numbers above for the 10M-user dataset.
- DAT-022, DAT-023, DAT-024 and IAM-034 each have a before/after measurement from this job.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Bulk seed script produces the target row counts | load | ✅ Done (`scale-seed.sh` fails unless every count matches) |
| 2 | Scale run with thresholds and regression report | load | ✅ Done (`scale-run.sh`, `scale_report.py`, `test_scale_report.py`) |

## Related
TST-026 (nightly load smoke), DAT-022, DAT-023, DAT-024, IAM-034 (`Authorize` decodes the whole policy set on every call, filed with the ZAP/k6 work).

## Priority
Queued after the current wave (owner, 2026-12-09). Run it first in that wave, so the fixes have a baseline to beat.

## Fix 2026-12-19

The scale job: `.github/workflows/scale.yml` (weekly and `workflow_dispatch`; inputs `scale`, `app_ref`, `runner`). The design, the measured sizes and the report are in [`docs/operations/load-testing.md`](../../../operations/load-testing.md#8-scale-baseline-tst-030).

**What changed**
- `tests/load/scale/seed.sql` and `tests/load/stack/scale-seed.sh`: bulk seed inside Postgres (`generate_series`, data-modifying CTEs on the real schema, indexes in place): `SCALE` users with identity, default profile, 5 sessions, 20 refresh tokens (10 % expired and 5 % revoked within the 7-day window) and 5 `auth_events` across 7 monthly partitions, plus 100k users in a second tenant. Postgres is tuned for the load, `VACUUM ANALYZE` follows, the row counts are checked, and the estimated size is checked against the free disk first.
- `tests/load/stack/scale-run.sh`: times the refresh-token purge with the app down (batches of 10,000, the statement `oauth.DeleteExpired` sends), starts the app, runs the k6 and ghz scenarios at 10x the smoke rate (`SCENARIO=scale` in `auth_load.js`, `oauth_load.js`, `oauth_code_introspect_load.js`; ghz at 80 rps), reads table and index sizes and the HOT ratio on `users`.
- `tests/load/stack/scale_report.py`: `report.json` and `report.md`, compared with the last run on `main` of the same scale; fails on a regression beyond a stated tolerance (p95 +25 % and 5 ms, purge +50 % and 5 s, size +10 % and 64 MiB, HOT ratio -5 points). `report-regression.sh` gained `FAIL_ON_REGRESSION` and `REPORT_ISSUE`. `test_scale_report.py` covers the report and the comparison.
- `seed.py`: `refresh` mints new admin and service tokens and refresh chains for a stack seeded hours ago; `MAX_CONCURRENT_SESSIONS` for the scale stack. `compose.scale.yml` raises the per-client token budget and the PDP budget.
- The first measured report and the before/after notes for DAT-022, DAT-023, DAT-024 and IAM-034 are in `docs/operations/load-testing.md` (Scale baseline).

**Measured** (one run each, 4 vCPU / 15 GB VM): 100k users seeded in 170 s (1.73 GiB), 1M users in 1,781 s (16.4 GiB). At 100k every 10x scenario met its target except introspect (52 ms against 50) and refresh rotation (370 ms against 300); at 1M the user list (1.4 s), the auth-events list (4.1 s), login (4.3 s, beside those lists) and refresh (356 ms) do not.

**Findings, not fixed here:** (1) the refresh grant holds a transaction connection and reads through a second one, so 25 concurrent refreshes exhaust the 25-connection pool and wedge the server until the requests time out; (2) the auth-events list runs an exact `count(*)` per tenant, seconds at 5M events; (3) the first user-list page costs 0.6-1.2 s at 1M users; (4) introspect p95 sits at 50 ms at 10x (noise-bound).

**Left open**
- 10M users: needs a runner with about 260 GiB of disk and more than the 6-hour job limit for the seed; the sizes extrapolate (about 165 GiB), the latencies do not. Nothing is claimed for 10M.
- The job has not run on a GitHub-hosted runner: a workflow file cannot be dispatched before it is on `main`. The first run after merge is the check of the default `scale` (1,000,000) against the runner's disk; the disk guard in `scale-seed.sh` stops it with a message if it does not fit.
- DAT-022's "row count bounded after N rotations" test: the seed assumes a revoked share and does not rotate.
- The four findings above need tickets.

## Measured 2026-12-25
The job runs on a hosted runner at 1M users and every step meets its target (run 51760736866; `docs/operations/load-testing.md`, "After the fixes"). That run was red because the comparison with 2026-12-20 flagged the tail of five metrics; a second run on the same code (51772758060) is green with none of them, so it was runner noise.
