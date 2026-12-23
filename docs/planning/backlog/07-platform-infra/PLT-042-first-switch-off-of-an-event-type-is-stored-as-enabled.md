# PLT-042: The first switch-off of an event type is stored as enabled, so the tenant-wide master switch does nothing until it is switched off twice

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-30 and C-EVT-37) |
| Mode | Both |
| Component | `internal/event/service_config.go` (`SetEnabled`, the `Create` branch), `internal/event/model_tenant_event_type.go`, `internal/event/repository_tenant_event_type.go` |
| Standard | The "master switch" the Event Types tab promises: disabling an event stops it at the source |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
A tenant has no row in `tenant_event_types` for an event type until someone sets it. `PUT /tenant-event-types` `{event_type_id, enabled:false}` for such a type takes the create branch, which builds `TenantEventType{Enabled: false}` and calls `Create`. GORM omits a zero value from the INSERT when the column has a default, so the row is stored with the column default `true`, and the response says `enabled: true`. Only the second switch-off (now an update by map) stores `false`. The console shows "tenant.created disabled", then the switch snaps back on.

## Evidence
- Case C-EVT-37: `PUT /api/v1/tenant-event-types {event_type_id, enabled:false}` for a type with no override answers 200 with `"enabled": true`, and `GET /tenant-event-types` lists it as `enabled: true`. The same call a second time answers `enabled: false` and stores it.
- Case C-EVT-30: the switch of an untouched type is clicked; the "… disabled" toast appears and the switch returns to checked (the list is rebuilt from the response).
- The audit row `tenant_event_type.set_enabled` records `after.enabled: true` for the first call, so the trail agrees with the wrong state.

## Impact / failure scenario
An admin who disables an event type (for example to stop `user.deleted` reaching every webhook and the broker) is told it is disabled while it keeps being delivered. The failure is silent and happens on exactly the first use.

## Recommended fix
Save the row with the value the caller sent: create with `Select("*")`/`Omit` rules that keep a false boolean, or insert through a map as the update path does, or declare the model field a pointer. Add the regression test at the repository level, where the zero value is dropped.

## Acceptance criteria
- [ ] The first `PUT /tenant-event-types` with `enabled:false` stores and returns `false`.
- [ ] Cases C-EVT-30 and C-EVT-37 pass without `knownBug`.

## Tests to add
- Go: a repository test that creates a `TenantEventType{Enabled:false}` against a column with a default and reads it back; a service test for the first switch-off.
- Remove the `knownBug('PLT-042', …)` lines from C-EVT-30 and C-EVT-37.
