# DAT-029: The load tier's plan check fails every "with total" list case: GORM dry-run cannot capture the capped count

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Low |
| Confidence | Confirmed (`go test -tags load -run TestHotPathPlans ./tests/load/` at 1M users, 2026-12-24) |
| Mode | Both |
| Component | `tests/load/explain_test.go` (`recorder`, dry-run capture), `internal/platform/database/base_repository.go` (`CountCapped`) |
| Standard | DAT-011 test-plan row 3 (every hot-path query EXPLAINed at 1M rows) |
| Found | Running the load tier for the scale-threshold work, branch `perf-scale-thresholds`, 2026-12-24 |

## Summary
`TestHotPathPlans` captures the SQL a repository sends through a GORM dry-run session. `CountCapped` (DAT-024) sends its count through `Raw("SELECT count(*) FROM (?) AS capped", …).Scan(&total)`, which GORM refuses in dry-run mode. The three cases that ask for a total fail before any plan is read: "users list, small tenant, with total", "users list, username filter, with total" and "users list, email filter, with total" (`dry run mode unsupported`). The no-total cases and the token, session and auth-event cases pass.

So the capped counts of the user list, which DAT-026 bounded, are not plan-checked at 1M users by this tier. `TestUserList_FirstPageIsBounded` (integration, 250k users) covers the default count.

## Recommended fix
Capture through a callback on the `Raw` path too, or run the call against the real database inside a rolled-back transaction with `auto_explain`, or give `CountCapped` a dry-run-friendly form (a `Session` `Count` on the capped subquery).

## Acceptance criteria
- [x] The three "with total" cases run their capped count through EXPLAIN and pass.

## Related
DAT-024, DAT-026, DAT-011.

## Fix 2026-12-25
`CountCapped` counts with GORM's `Count` over the capped subquery instead of `Raw` and `Scan`. The SQL is the same and a dry run renders it. The context goes in the same `Session` as `NewDB`; a chained `WithContext` would bring the caller's joins and filters back onto the outer count.

The plan check also covers the sign-in log's capped count (DAT-025), and no longer fails on a sequential scan that reads no block (next month's empty partition).

**Result:** `TestHotPathPlans` at 1,000,000 users on Postgres 16, all 18 cases pass. Capped counts: email filter 9 ms, username filter 8 ms, small tenant 65 ms, sign-in log 5 ms.

**Tests:** `TestCountCapped` ("a dry run renders the capped count").

**DB:** none
