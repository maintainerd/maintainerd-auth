# PLT-023: auth_events partition manager only ensures "next month" (and computes it with `AddDate`), so restarts after >1 month of downtime, or a first start on 29-31 January, leave a month with no partition and all its audit inserts fail

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authevent/partition.go`, migration `060_create_auth_events_table.go` |
| Standard | Data integrity / audit completeness (SOC 2 CC7.2) |

## Summary
`auth_events` is range-partitioned by month with **no DEFAULT partition**. The migration creates the current and next month once, at migration time. Afterwards `StartPartitionManager` only ever creates `time.Now().AddDate(0, 1, 0)`'s month. Two gaps follow:
1. If the service is down across a month boundary (staging, on-prem, a long outage) and restarts in month M+2, the manager creates M+3 but not M+2. Every `auth_events` insert fails with "no partition of relation found" until M+3 begins.
2. `AddDate(0,1,0)` normalises overflowing dates: on 29-31 January it yields early March, so a process whose first daily tick happens then creates March and skips February.

## Evidence
`internal/authevent/partition.go:19-22`:
```go
nextMonth := time.Now().AddDate(0, 1, 0)
partName := partitionName(nextMonth)
partStart := time.Date(nextMonth.Year(), nextMonth.Month(), 1, 0, 0, 0, 0, time.UTC)
partEnd := partStart.AddDate(0, 1, 0)
```
`partition.go:41-62`: the manager ensures only `EnsureNextPartition` (at start and daily).
Migration `060_create_auth_events_table.go` (the DO block creating `this_month` and `next_month`): no `DEFAULT` partition is ever created. Migrations run once (`schema_migrations`), so this is not repeated on restart.
Also `time.Now()` is local time while the bounds use UTC year/month, which mismatches at month edges on non-UTC hosts.

## Impact / failure scenario
After a restart in a month with no partition, every login, MFA and admin event write to `auth_events` fails. Writes are best-effort, so authentication keeps working but the security audit trail for that month is silently empty.

## Root cause
"Pre-create next month" assumes continuous uptime since migration, plus `AddDate` overflow semantics.

## Recommended fix
On startup and daily, ensure partitions for the **current** month and the next N months (for example 2), using UTC and `time.Date(y, m+1, 1, …)` arithmetic. Optionally add a `DEFAULT` partition as a safety net, with monitoring that alerts if it ever receives rows.

## Acceptance criteria
- [ ] Starting the service with the current month's partition missing creates it before serving.
- [ ] Partition computation on 2027-01-31 yields February.
- [ ] An `auth_events` insert never fails for lack of a partition in a 3-month window.

## Tests to add
- Unit test for a pure `partitionsToEnsure(now)` helper (Jan 31, Dec 15, month boundaries in non-UTC zones).
- Integration test: drop the current partition, run the ensure function, insert an event.

## Related
- PLT-009 (partition dropping ignores tenant retention), PLT-013 (audit coverage).

## Fix 2026-11-28 (second pass)
Commit `db7ecbb1`. `EnsureNextPartition` is replaced by `EnsurePartitions`, which creates the current month and the next two (`partitionsToEnsure(now)`). It works in UTC with `time.Date(y, m+i, 1, …)`, so 31 January yields February. `StartPartitionManager` runs the first ensure synchronously before starting its ticker goroutine, so the server never starts without the current month.
Test: `TestPartitionsToEnsure` (Jan 31 → Jan/Feb/Mar; Dec 15 → Dec/Jan/Feb; a UTC+2 time just after midnight on 1 Feb still maps to January). It did not build before. The authevent and cmd/server tests pass.
Not done: a DEFAULT partition safety net (optional in the ticket; it would need monitoring).
