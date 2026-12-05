# PLT-009: Retention runner drops every `auth_events` partition older than 365 days for all tenants, ignoring tenant `audit_config.retention_days` (allowed up to 3650)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authevent/service_retention.go`, `internal/authevent/partition.go`, `cmd/server/workers.go`, `internal/tenant/validation_setting.go` |
| Standard | SOC 2 CC7.2 / PCI DSS 10.7 (audit trail retention); CWE-1188 (insecure default), data integrity |

## Summary
Tenants can set `audit_config.retention_days` between 1 and 3650, and the row-level purge (`DeleteExpiredByAuditConfig`) honours it. The same runner, on the same tick, also calls `DropExpiredPartitions` with a fixed cutoff of `now - DefaultRetentionPeriod` (365 days) and `DROP TABLE`s every monthly partition entirely before it. A tenant configured for, say, 7-year retention silently loses all authentication audit events older than about 12-13 months. Dropping a table is irreversible, and the immutability trigger cannot prevent it.

## Evidence
`cmd/server/workers.go:33`: `startRetentionRunner(ctx, ..., authevent.DefaultRetentionPeriod, ...)`.
`internal/authevent/service_retention.go:14`: `DefaultRetentionPeriod = 365 * 24 * time.Hour`.
`service_retention.go:55-67`:
```go
count, cutoff, err := deleteExpiredAuthEvents(ctx, deleter, now, retention) // per-tenant config
...
cutoffForPartitions := now.Add(-retention)
dropped, err := DropExpiredPartitions(ctx, db, cutoffForPartitions)
```
`internal/authevent/partition.go:84-90`:
```go
if partEnd.Before(cutoff) || partEnd.Equal(cutoff) {
    sql := fmt.Sprintf("DROP TABLE IF EXISTS %s", partName) // nosemgrep
    if err := db.WithContext(ctx).Exec(sql).Error; err != nil {
```
`internal/tenant/validation_setting.go:76-78`: `retention_days must be between 1 and 3650`.
`internal/authevent/repository_event.go:214-243`: the per-tenant DELETE honours the configured value, so the two mechanisms contradict each other.

## Impact / failure scenario
A regulated tenant sets `retention_days: 2555` (7 years) for SOX/PCI evidence. After roughly 13 months the partition holding their oldest events is dropped. Auditors later find no login history for the period, and nothing in the product signals that it happened (only an INFO "dropped expired partitions" log).

## Root cause
Two retention mechanisms with different policies. The partition drop was added as a performance optimisation and uses the global default instead of the maximum configured retention.

## Recommended fix
Compute the partition cutoff as `now - max(retention_days over all tenants, DefaultRetentionPeriod)`, or skip `DropExpiredPartitions` whenever any tenant's configured retention exceeds the partition age. Alternatively, cap the validation at the global retention and document it. Emit a WARN-level audit/system event before dropping partitions.

## Acceptance criteria
- [ ] With one tenant at 3650 days, no partition younger than 3650 days is dropped.
- [ ] With all tenants at ≤365 days, partition dropping still happens (performance preserved).
- [ ] Validation limits and actual retention behaviour agree and are documented.

## Tests to add
- Unit test for a cutoff helper: given tenant configs {90, 3650}, the partition cutoff is 3650 days.
- Integration test (tag `integration`): create old partitions, set one tenant to 3650, run the retention tick, assert the partitions remain.

## Related
- PLT-023 (partition creation gaps), PLT-013 (audit completeness).

## Fix 2026-11-28 (second pass)
Commit `db7ecbb1`. The retention tick computes `partitionDropCutoff` as now minus the longest `audit_config.retention_days` across `tenant_settings`, never shorter than the default (365 d), before calling `DropExpiredPartitions`. If that read fails, no partition is dropped on that tick. The per-tenant row delete is unchanged, so tenants with short retention still lose their old rows; only whole-partition drops wait for the longest tenant. Validation (1-3650 days) and behaviour now agree.
Test: `TestPartitionDropCutoff_UsesLongestTenantRetention` (3650 → 10-year cutoff; 90 → default). It did not build before: no helper.
Not done: a WARN event before dropping (the existing INFO log per dropped partition stays).
