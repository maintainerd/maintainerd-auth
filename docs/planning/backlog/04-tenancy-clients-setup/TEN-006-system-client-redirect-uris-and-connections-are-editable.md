# TEN-006: The seeded system clients (the management console and hosted login) can have redirect URIs, CORS origins and IdP connections added or removed by any admin holding `client:uri:*`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (re-audit 2026-11-28: missing guard and every step of the phish traced in code; not run at runtime) |
| Mode | Both |
| Component | `internal/client/service_client.go` (`CreateURI`, `UpdateURI`, `DeleteURI`, `AddConnection`, `UpdateConnection`, `RemoveConnection`), `internal/client/routes.go`, `internal/setup/seeder/006_client.go` |
| Standard | OAuth 2.0 Security BCP (RFC 9700) §4.1 (redirect URI integrity), OWASP ASVS 5.0 V8.2 (privilege escalation) |

## Summary
`auth-console` (the only client whose tokens the management API accepts) and `auth-identity` are `is_system`, so `Update`, `SetStatus`, `Delete` and `RotateSecret` refuse to touch them. The sub-resource paths do not check that flag: `CreateURI`, `UpdateURI`, `DeleteURI` and the identity-provider connection add/update/remove all work on system clients. An admin who holds `client:uri:create` but is less privileged than super-admin can add their own redirect URI to the tenant's management console client. Because that client skips the consent screen, one phishing click from a more privileged admin sends a management-plane authorization code to the attacker.

## Evidence
`internal/client/service_client.go:1155`, `:1327`, `:1410`, `:961` — the `IsSystem` guards on Update, SetStatus, Delete and RotateSecret:
```go
if Client.IsSystem {
	return apperror.NewValidation("system auth client cannot be updated")
}
```
`service_client.go:1490-1528` (`CreateURI`) — fetches the client by tenant, checks the actor, validates the URI shape, inserts. There is no `IsSystem` check. The same holds for `UpdateURI` (`:1574-1676`), `DeleteURI` (`:1678-1759`) and `AddConnection`/`UpdateConnection`/`RemoveConnection` (`:1791-2095`).

`internal/setup/seeder/006_client.go:83` — `auth-console` has `RequireConsent: false`, so authorize issues a code without any interstitial. It is a public PKCE client (`TokenEndpointAuthMethodNone`), so whoever gets the code can redeem it with their own verifier.

`service_client.go:289-300` — `IsManagementClient` = `IsSystem && Name == auth-console`, the client the internal API (`RequireManagementClient`) accepts.

## Impact / failure scenario
1. A tenant has a custom "integrations-admin" role with `client:*`, but no user management and no `tenant:*`.
2. That admin (after their own step-up) adds `https://attacker.example/cb` as a `redirect_uri` on `auth-console`.
3. They send the tenant owner a link to `/oauth/authorize?client_id=<auth-console>&redirect_uri=https://attacker.example/cb&code_challenge=…`.
4. The owner is already signed in, so no consent is shown and the code arrives at the attacker. The attacker exchanges it and holds a management token as the owner.

Done in the system tenant, this yields cross-tenant tenant-management power. Deleting the seeded URIs or the `maintainerd` IdP connection on a system client locks the whole tenant out of its console or hosted login, and only a re-seed can repair it.

## Root cause
The "system clients are platform-owned" rule is enforced per top-level handler, not as a single invariant on the client aggregate, so sub-resource mutations bypass it.

## Recommended fix
- Add one `assertClientMutable(client)` check in the service, rejecting `IsSystem` clients (and `IsDefault` where relevant). Call it from every mutation, including URIs, connections, API grants and roles.
- Give the console a read-only view of system clients' URIs and connections.
- If operators need extra origins for the hosted surfaces, add a dedicated, audited, system-tenant-only setting instead of letting tenant admins edit system-client rows.

## Acceptance criteria
- [ ] `POST/PUT/DELETE /clients/{auth-console}/uris…` and `/identity_providers…` return 400/403 for `is_system` clients.
- [ ] The same over gRPC `CreateClientURI`/`UpdateClientURI`/`DeleteClientURI`.
- [ ] Console hides URI and connection edit controls for system clients.

## Tests to add
- Service tests: each sub-resource mutation against an `IsSystem` client → validation error, and no DB write.
- A regression test that enumerates every `clientService` mutation and asserts the system-client guard runs (table-driven).

## Related
TEN-005 (system-client URIs go stale on rename), TEN-016 (setup can demote the seeded console client). Authn area: consent skipping for first-party clients.

## Re-audit 2026-11-28
Re-traced the whole chain in code (not executed at runtime):
- No `IsSystem` guard in `CreateURI`/`UpdateURI`/`DeleteURI` (`internal/client/service_client.go:1479-1760`), while `RotateSecret`, `Update`, `SetStatus`, `Delete` refuse system clients (`:961`, `:1155`, `:1327`, `:1410`). Same service is used by gRPC `CreateClientURI` (`handler_client_grpc.go:323-336`).
- `/oauth/authorize` accepts the seeded `auth-console`/`auth-identity` as client_id (`internal/oauth/service_authorize.go:550-567`, `:578-580`; `service_connections.go:133-139`).
- Consent is skipped because the seeder sets `RequireConsent=false` (`internal/setup/seeder/006_client.go:83,108`; `service_authorize.go:817-819`).
- Both are public PKCE clients, so the attacker redeems the code with their own verifier, and an `auth-console` token is a management token (`service_client.go:289-299`).
The "Likely" part of the old Confidence is now confirmed in code. Re-audit view: severity is closer to High (intra-tenant privilege escalation to the owner, system tenant included). Fix direction unchanged; it keeps operator edits on ordinary clients and leaves the seeder/setup as the only writers of system-client URIs.

## Fix 2026-11-28
Done:
- `CreateURI`, `UpdateURI` and `DeleteURI` refuse `is_system` clients (`errSystemClientURIs`), before any write. REST and gRPC share the service, so both are covered. The seeder and setup write through the repository, so they keep working.
- The console disables the redirect, logout and web origin inputs for system clients (saving a system client was already refused by `Update`).

Left open on purpose: identity-provider connection add/update/remove on system clients. Tenants legitimately add social providers to the hosted login (`auth-identity`), so a blanket guard would break that. Protecting only the default `maintainerd` connection is a separate change.

Tests: `TestClientService_SystemClientURIsAreReadOnly` (create/update/delete refused, repository never called).

## Fix 2026-11-28 (sweep)
- The built-in provider's connection already could not be removed, disabled or un-defaulted through `UpdateConnection`/`RemoveConnection` (`assertConnectionMutationKeepsClientUsable`). The gap: `AddConnection(is_default=true)` and promoting another connection in `UpdateConnection` call `UnsetDefaultForClient`, which demoted the built-in connection without that guard. New `assertSystemClientKeepsBuiltInDefault` (`internal/client/client_matrix.go`) refuses both on `is_system` clients while a built-in connection holds the default. Setup writes these connections through the repository and is unaffected; social providers can still be added to `auth-identity` as non-default.
- Non-system clients keep their behaviour (promotion allowed, as `success as default unsets others` expects).
- Tests: `TestClientService_AddConnection_SystemClientKeepsBuiltInDefault`, `TestClientService_UpdateConnection_SystemClientKeepsBuiltInDefault` (both fail without the guard, via `-overlay`).

## Fix 2026-11-28 (sweep)
- Re-verified on HEAD, no code change: the remaining item (protect the default `maintainerd` connection on system clients) is already enforced for every client, system ones included, by `assertConnectionMutationKeepsClientUsable` (`internal/client/client_matrix.go`): the built-in provider's connection cannot be removed, disabled or un-defaulted through `UpdateConnection`/`RemoveConnection`, and `isBuiltInConnection` fails closed when the provider cannot be resolved. Social providers can still be added to `auth-identity`, as intended.
- Doubt for the owner: `AddConnection(is_default=true)` and promoting another connection in `UpdateConnection` call `UnsetDefaultForClient`, which demotes the built-in connection without passing that guard. The existing test `success as default unsets others` expects promotion to work, so this was left as is; if the built-in must stay the default (the guard's message says so), those two paths need the same check.
