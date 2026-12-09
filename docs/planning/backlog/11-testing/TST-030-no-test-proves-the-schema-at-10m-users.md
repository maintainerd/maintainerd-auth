# TST-030: No test proves the schema and hot paths at 10M users; load tests run on a small seeded database

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
| 1 | Bulk seed script produces the target row counts | load | ⬜ Todo |
| 2 | Scale run with thresholds and regression report | load | ⬜ Todo |

## Related
TST-026 (nightly load smoke), DAT-022, DAT-023, DAT-024, IAM-034 (`Authorize` decodes the whole policy set on every call, filed with the ZAP/k6 work).

## Priority
Queued after the current wave (owner, 2026-12-09). Run it first in that wave, so the fixes have a baseline to beat.
