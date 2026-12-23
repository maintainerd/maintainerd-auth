# PLT-043: Audit rows of updates and status changes carry only the new value, and their payloads have a different shape per action

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-AUD-15 (shapes seen in C-AUD-13 and C-AUD-14)) |
| Mode | Both |
| Component | `internal/user/service_user_audit.go`, `internal/iam/service_role.go` (the `record`/`Change` calls), `internal/auditlog/recorder.go` |
| Standard | NIST SP 800-53 AU-3 (content of audit records: the old and the new value), PCI DSS 10.2.1.2 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The audit log stores `changes` as `{before, after}`, but updates record only `after`, and status changes record only the new status. A reviewer cannot tell what an `update` replaced. The payload of a create or update is also a raw Go struct dump with capitalised field names (`Email`, `UserUUID`, `LoginCount`, a nested `Tenant`) for users, while roles use snake_case, and `delete` records only the id.

## Evidence
- Case C-AUD-15: after `PUT /roles/{id}` (description "before" → "after") the `role.update` row has `changes = {"after": {…}}` and no `before`; `role.set_status` has `{"after": {"status": "inactive"}}`.
- Case C-AUD-13: `user.update` carries `after` only, as a struct dump with `Email`, `Phone`, `Tenant{…}`; `user.set_status` carries `{"after":{"status":"inactive"}}`; `user.delete` carries `{"before":{"id":…}}`; `user.assign_roles` carries `after.role_ids` only.
- The Changes card of an audit entry therefore shows two unrelated JSON shapes depending on the action.

## Impact / failure scenario
The audit log says that something changed, not what it replaced. Investigating "who turned this role off, and what was it before" needs a database backup.

## Recommended fix
Capture the before-snapshot in the service transaction (the value is already loaded for the update) and record `Change{Before, After}` for every update and status change, with one snake_case DTO per resource instead of the model struct.

## Acceptance criteria
- [ ] `role.update`, `user.update`, `*.set_status` rows carry `before` and `after`.
- [ ] User and role rows use the same key style.
- [ ] Case C-AUD-15 passes without `knownBug`.

## Tests to add
- Go: a service test per recorder call asserting both halves.
- Remove the `knownBug('PLT-043', …)` line from C-AUD-15.
