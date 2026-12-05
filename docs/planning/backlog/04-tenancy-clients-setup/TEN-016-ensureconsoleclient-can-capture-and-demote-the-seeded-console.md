# TEN-016: `EnsureConsoleClient` trusts the caller's `name`: passing `auth-console` takes over auth's own management console client (adding redirect URIs and clearing `is_system`), and the in-flight change makes that unvalidated name the public `client_id`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (gRPC SetupService, bootstrap-token holder) |
| Component | `internal/setup/service_setup_provision.go` (`EnsureConsoleClient`, `consoleClientIdentifier`), **in-flight file** |
| Standard | — |

## Summary
`EnsureConsoleClient` is "ensure means converge". It looks up a client by the caller's `name` in the system tenant, and if one exists it:
- clears `is_system` on it ("a row left over from a version of this RPC"),
- links the built-in IdP,
- adds API grants,
- adds the caller's redirect, logout and CORS URIs.

The name is not checked against the reserved seeded names. A call with `name = "auth-console"` therefore converges on auth's own seeded management console. That console stops being `is_system`, and the management API accepts tokens only from a client that is `IsSystem && Name == auth-console`. Every console session is then refused, permanently, because setup locks right after. The caller's redirect URIs also land on the management client. Separately, the in-flight change uses the raw, unvalidated `name` as the OAuth `client_id`.

## Evidence
`internal/setup/service_setup_provision.go:536-539` — the only check on `name`:
```go
name := strings.TrimSpace(req.Name)
if name == "" {
	return nil, apperror.NewValidation("console client name is required")
}
```
`:565-584` — the existing record is adopted and demoted:
```go
record, err := txClientRepo.FindByNameAndTenantID(name, sysTenant.TenantID)
...
if record.IsSystem {
	record.IsSystem = false
	... Update("is_system", false)
```
`:600-668` — IdP link, API grants and the caller's URIs (plus derived CORS origins) are then written onto that record.

`internal/client/service_client.go:298` — `return c.IsSystem && c.Name == shared.SystemClientNameAuthConsole` (the management-client check behind `RequireManagementClient`, `internal/server/router.go:58`).

In-flight: `:587-591` and `:707-709` — the new client's `identifier` (its public OAuth `client_id`) is `strings.TrimSpace(name)`. Any characters, up to the 100-char name column, become a client_id that is globally unique (`uq_clients_identifier`) across all tenants. It is unrelated to `generateUniqueClientIdentifier`'s alphabet, and a re-create after soft delete reuses the same id.

## Impact / failure scenario
- A misconfigured orchestrator (or core with a `CONSOLE_CLIENT_NAME`-style override) sends `auth-console` or `auth-identity`. Auth's own console permanently loses management access. There is no recovery path short of a DB edit, because setup is locked once `CreateAdmin` runs.
- External redirect URIs are attached to auth's first-party management client (compare TEN-006).
- In-flight: names such as `maintainerd console` or names containing `/` or `?` become client_ids that break URL construction in clients. A soft-deleted and re-created console silently reuses the old public id, which `generateUniqueClientIdentifier` deliberately avoids ("reusing a retired client_id would silently re-point anything still holding it").

## Root cause
The client name is used as both the convergence key and the public identifier, without the reserved-name and charset rules every other client path applies.

## Recommended fix
- Reject `shared.SystemClientNameAuthConsole`, `shared.SystemClientNameAuthIdentity` and any existing `is_system` client whose name was not created by this RPC. Track provenance (for example `created_by_setup_rpc`) instead of clearing `is_system` on whatever matches.
- Validate `name` like the client DTO (3-50 chars), and validate the derived identifier as `^[a-z0-9][a-z0-9-]{2,62}$`.
- If a stable client_id is the goal (in-flight intent), take it as an explicit validated field, and check `ExistsByIdentifier` including soft-deleted rows.

## Acceptance criteria
- [ ] `EnsureConsoleClient{name:"auth-console"}` and `{name:"auth-identity"}` return `InvalidArgument` and change nothing.
- [ ] An invalid name or identifier (spaces, `/`, >63 chars) is rejected.
- [ ] Re-running with the same valid name stays idempotent.

## Tests to add
- `service_setup_console_client_test.go`: reserved names → validation error, with no `Update("is_system", false)` executed.
- Identifier validation table test.
- Test that converging on an existing non-setup client is refused.

## Related
TEN-006 (system-client sub-resources editable), TEN-020 (gRPC setup DTO validation skipped). Ecosystem area: core's console registration (`maintainerd/internal/setup/orchestrator.go:495-546` currently sends `maintainerd-console` / `maintainerd-secret-console`).

## Fix 2026-11-28
Commit 6ae266ee. `setupService.EnsureConsoleClient` rejects the seeded names `auth-console` and `auth-identity` (case-insensitive) and names outside 3–50 characters, before any lookup. The converge path (clear `is_system`, add the caller's URIs) can therefore no longer capture and demote auth's own management console.
- Test: `TestEnsureConsoleClientRefusesSeededNames`. It fails without the fix.
- Not done: no provenance column for RPC-created clients. The in-flight raw identifier is not validated further.
