# TEN-005: Renaming a tenant leaves its seeded console/identity clients pointing at the old subdomain, which breaks sign-in to that tenant's console and hosted login

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_tenant.go` (`Update`), `internal/setup/seeder/006_client.go`, `internal/setup/seeder/007_client_uri.go`, `internal/client/cors_origins.go`, `web/console/src/utils/oauthFlow.ts` |
| Standard | — |

## Summary
A tenant's `name` is its DNS slug (`{name}.console…`, `{name}.identity…`). When the tenant is created, the seeder writes that host into the tenant's two system clients: the `auth-console`/`auth-identity` redirect, origin, CORS and logout URIs, and their `domain`. `PUT /tenants/{uuid}` (and gRPC `UpdateTenant`) lets the tenant be renamed, but nothing re-derives those rows. After a rename the console and the hosted identity app on the new subdomain send `redirect_uri = https://<new>…/callback`, which matches nothing registered, and their CORS origin is no longer allow-listed. Nobody can sign in to that tenant's console or hosted login until someone renames it back.

## Evidence
`internal/setup/seeder/007_client_uri.go:17-41` — URIs derived from the name when seeding:
```go
consoleHostName := shared.FrontendURL(shared.FrontendSurfaceConsole, tenantName, tenantIsSystem, "")
identityHostName := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, tenantIsSystem, "")
...
{URI: consoleHostName + "/auth/callback", Type: shared.ClientURITypeRedirect},
{URI: consoleHostName, Type: shared.ClientURITypeCORSOrigin},
```
`internal/setup/seeder/006_client.go:50-51,69,94` — same for `Domain` on both system clients.

`internal/tenant/service_tenant.go:283-314` — `Update` validates the new slug and saves it. The seeder runs only in `Create` (`:224-231`), never on rename.

`web/console/src/utils/oauthFlow.ts:48-50` — the console's redirect URI is always the current origin:
```ts
export function consoleRedirectUri(): string {
  return `${window.location.origin}${OAUTH_CALLBACK_ROUTE}`
}
```
The identity app does the same (`web/identity/src/utils/oauthFlow.test.ts:24`). `MatchClientRedirectURI` is exact-match (`internal/client/redirect_match.go:29-48`), so authorize fails. The CORS allow-list reads only stored `cors_origin_uri` rows (`internal/client/cors_origins.go:144-163`), and the first-party host tier was removed in commit `1ea61a5b`, so the new host also gets no CORS.

## Impact / failure scenario
- A tenant admin renames `acme` → `acme-corp` (allowed for any tenant member with `tenant:update`, see TEN-003). Every admin and end user of that tenant is locked out of the console and hosted login. The tenant's own admins cannot fix it, because fixing it needs the console. Only a system-tenant admin renaming it back restores access.
- The old slug becomes free. Another tenant can be created as `acme`, while the renamed tenant's system clients still list `https://acme.console…/auth/callback` and `https://acme.identity…` as trusted redirect and CORS targets on the other tenant's hosts. This is stale cross-tenant trust; it is not directly exploitable today because the hosted SPAs are platform code.

## Root cause
Values derived from the slug are copied into client rows when the tenant is seeded, instead of being computed from the current slug, and the rename path does not keep them in sync.

## Recommended fix
Choose one:
- Recommended: compute the system clients' hosted-surface URIs and origins dynamically from the tenant's current name (`shared.FrontendURL`) at match time in `MatchClientRedirectURI`, the CORS resolver and logout validation, for `is_system` console/identity clients only. Store nothing derived.
- Alternatively, inside the `Update` transaction, when `name` changes, rewrite the system clients' derived `client_uris` and `domain` (the seeder already has idempotent upsert logic in `SeedClientURIs`; add a "replace derived URIs" mode). Optionally keep the old slug reserved for a cool-down period.
- Combined with TEN-003, consider forbidding renames outside the system tenant entirely.

## Acceptance criteria
- [ ] After `PUT /tenants/{uuid}` with a new name, an authorization-code login from `https://<new>.console…` and from `https://<new>.identity…` succeeds.
- [ ] No `client_uris` row of the renamed tenant still references the old host.
- [ ] Integration test: rename, then sign in to the console.

## Tests to add
- Service test on `tenantService.Update` with a name change, asserting that the system clients' derived URIs/domain are updated in the same transaction (or that matching resolves dynamically).
- Redirect-matching test for a system client after the tenant is renamed.

## Related
TEN-003 (who may rename), TEN-012 (CORS origins are stored, not derived), TEN-014 (`domain` semantics), TEN-006 (system-client URIs are otherwise freely editable).

## Fix 2026-11-28
Commit 3b9972e0. `tenantService.Update` now calls `retargetSystemClientHosts` (`internal/tenant/repository_tenant.go`) inside the same transaction when the name changes. For the console and identity surfaces, it rewrites the tenant's system-client `client_uris` that equal the old derived host (`shared.FrontendURL(surface, old, false, "")`) or sit under it (`old/…`) to the new host, keeping the path. It also rewrites `clients.domain` where it equals the old host. Custom (non-derived) URIs are untouched. HTTP `PUT /tenants/{uuid}` and gRPC `UpdateTenant` share this service, so both are covered. The system tenant still cannot be renamed. The CORS registry reloads on a miss, so the new origin is honoured on its first preflight.
- Test: `TestTenantService_Update/success_—_different_name,_no_conflict` now expects both UPDATEs per surface with exact old/new hosts. It fails without the fix.
- Not done: no integration test signs in after a rename. The old slug is not reserved for a cool-down. Who may rename stays with TEN-003.
