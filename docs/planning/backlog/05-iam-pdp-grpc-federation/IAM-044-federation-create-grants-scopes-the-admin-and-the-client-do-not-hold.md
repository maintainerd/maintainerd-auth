# IAM-044: An admin holding only `workload-identity-federation:create` can create a federation that grants scopes they do not hold, and scopes the client is not allowed

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-65) |
| Mode | Both |
| Component | `internal/federation/service_workload_identity_federation.go` (`create`, `update`: `AllowedScopes` is stored as sent), `internal/federation/validation_workload_identity_federation.go` (`scopeListRule` checks only the length) |
| Standard | The "cannot grant what you do not hold" rule every other grant path keeps (`shared.FirstUnheldElevatedPermission`: role→permission, client→permission, user→role) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
A federation's `allowed_scopes` is "the most this federation may ever grant". Create and update store whatever list is sent: no check against the permissions the acting admin holds, and none against the mapped client's own scopes. An admin whose role has `workload-identity-federation:read|create` only (with a TOTP session, so step-up is satisfied) created a federation for an `m2m` client whose configured scope is `user:read` with `allowed_scopes: ["user:read","user:delete"]`, and got 201.

## Evidence
- Case C-WLI-65: the admin's role holds the two federation permissions only; `POST /workload-identity-federations` with `allowed_scopes ["user:read","user:delete"]` answers 201 with the scopes stored.
- The client in the case has `allowed_scopes: ["user:read"]`; `user:delete` is not among them.

## Impact / failure scenario
A federation is a way to become the mapped client without its secret. Letting a lower-privileged admin write the scope list lets them mint access beyond their own, the escalation the other grant paths exist to stop. Whether the exchange re-intersects with the client's scopes should be checked in the same pass.

## Recommended fix
On create and update, refuse scopes the acting admin does not hold (the elevated-permission containment rule) and scopes outside the client's allowed scopes; document the intersection the exchange applies.

## Acceptance criteria
- [x] Create and update refuse a scope the admin does not hold or the client may not have (403 / 400 with the scope named).
- [x] Case C-WLI-65 passes without `knownBug`.

## Tests to add
- Go: service tests for both refusals, on create and update.
- Remove the `knownBug('IAM-044', …)` line from C-WLI-65.
