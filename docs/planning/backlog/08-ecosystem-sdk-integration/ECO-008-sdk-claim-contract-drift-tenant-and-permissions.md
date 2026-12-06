# ECO-008: The SDKs read claims auth never mints (`tenant`, `tenant_slug`, `permissions_by_service`) and ignore the `permissions` claim auth does mint, so tenant and permission checks silently misbehave

| Field | Value |
|---|---|
| Status | 🟨 Partial — SDKs done; core half deferred until core is built (ADR-0006) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go`, `authz/adapter.go`, `README.md`; maintainerd-sdk-javascript `src/verify.ts`, `docs/token-verification.md`; maintainerd `internal/platform/authz/authz.go` |
| Standard | RFC 9068 §2.2 (claims), RFC 8693 §4.2 |

## Summary
maintainerd-auth stamps the tenant as `tenant_id` (a UUID) and puts API authorization in a `permissions` array that is present only when an API audience was requested. The SDKs expose `tenant` (Go `Claims.Tenant`, JS `VerifiedToken.tenant`) from a `tenant` claim that is never minted, fall back to `tenant_slug` (also never minted), and read `permissions_by_service` (never minted). The scope-only helpers developers are pointed at (Go `auth.RequireScope`/`HasScope`, JS `scopes`) never see `permissions`. The documented example `if (tenant !== requestTenant) throw forbidden()` therefore always forbids, and `scopes.includes('core:write')` never passes for a role-granted permission.

## Evidence
Auth mints `tenant_id`. `maintainerd-auth/internal/platform/jwt/jwt.go:532-535`:
```go
if tenant := strings.TrimSpace(opts.TenantUUID); tenant != "" {
    claims["tenant_id"] = tenant
}
```
(This is on by default: `internal/secpolicy/defaults_setting.go:57`, `"additional_access_token_claims": []string{"roles", "tenant_id"}`.) Permissions go in the array: `internal/oauth/service_token.go:1013-1021` (`ExtraClaims["permissions"] = perms`, only when `apiAudience != ""`, `:1298-1300`). `grep` across `maintainerd-auth/internal` finds no `tenant_slug`, `permissions_by_service`, or `"tenant"` claim.

SDK reads:
- `maintainerd-sdk/auth/verifier.go:68-73`: `mc["tenant"]`, and `Scopes` from `scope` only. `RequireScope` (`:127-136`) checks only `Scopes`.
- `maintainerd-sdk/authz/adapter.go:21,34-35,104-110`: `ClaimPermissionsByService`, and `ClaimTenantSlug = "tenant_slug"` described as "Auth's tenant claim on tokens that do not use 'tenant'".
- `maintainerd-sdk-javascript/src/verify.ts:61-62`: `tenant: claims.tenant`, `scopes` from `scope` only.
- `maintainerd-sdk-javascript/docs/token-verification.md:174,192-195`:
```ts
const { tenant, scopes } = await verifier.verify(token)
if (tenant !== requestTenant) throw forbidden()
if (!scopes.includes('core:write')) throw forbidden()
```
- `maintainerd/internal/platform/authz/authz.go:94-107` parses `permissions_by_service`, which is dead input.

## Impact / failure scenario
- A Node RS following the docs rejects every request (tenant is `undefined`), or worse, a developer "fixes" it by dropping the tenant check.
- A Go RS using `auth.RequireScope("orders:write")` returns 403 for users whose roles grant `orders:write`, because it lives in `permissions`, not `scope`. Developers then add `orders:write` to client `allowed_scopes` to make it work, which turns a role check into a client-wide grant (ECO-019).
- The README claim "Both claim shapes Auth can mint are read" is false for the primitives external developers use.

## Root cause
The claim contract is undocumented and duplicated by hand in three codebases with no shared schema or contract test.

## Recommended fix
- Publish a token claim contract in `maintainerd-auth/docs` covering access, ID, and M2M tokens: `iss`, `aud`, `sub`, `tenant_id`, `client_id`, `scope`, `permissions`, `svc`, `sub_type`, `acr`/`amr`, `sid`, `cnf`.
- SDKs: map `tenant_id` → `tenant` (keep `tenant` as a fallback), expose `permissions` as a first-class field, and add `RequirePermission`/`hasPermission` helpers. Remove `tenant_slug`/`permissions_by_service` or mark them as reserved-for-future, with a test pinned to auth's actual output.
- Fix the doc examples.

## Acceptance criteria
- [ ] `VerifiedToken.tenant` / `Claims.Tenant` equals the auth `tenant_id` for a real token.
- [ ] A permission-granted (not scoped) user passes `RequirePermission`.
- [ ] The docs example runs green against a real auth.

## Tests to add
- Golden-token fixtures generated from auth's `GenerateAccessTokenWithOptionsContext` (copied into each SDK's tests) asserting the claim mapping.

## Related
ECO-003, ECO-019, ECO-027. Area 05.

## Re-audit 2026-11-28
Still valid. Line-number corrections: the doc example `if (tenant !== requestTenant) throw forbidden()` is at `maintainerd-sdk-javascript/docs/token-verification.md:54`, not :174/192-195 (the file has 106 lines). In the in-flight (uncommitted) SDK, `authz/adapter.go:96-114` now does read the `permissions` array through `appendClaimStrings` (`authz.Principal` path). The `auth.Claims` / `auth.RequireScope` path (`auth/verifier.go:64-74,127-136`) still reads `scope` only, so the permissions half of this ticket now applies only to that path. The `tenant` / `tenant_slug` / `permissions_by_service` half is unchanged (`grep` in maintainerd-auth/internal: 0 hits for `tenant_slug` and `permissions_by_service`).

## Fix 2026-11-28
Checked against `maintainerd-auth/internal/platform/jwt/jwt.go`: auth mints `tenant_id` (UUID) and a `permissions` array; never `tenant`, `tenant_slug` or `permissions_by_service`.
- Go `auth/verifier.go`: `Claims.Tenant` reads `tenant_id` (falls back to `tenant`); new `Claims.Permissions` from the `permissions` array; `HasScope`/`RequireScope` match scope OR permission (the same rule `authz.PrincipalFromClaims` already uses). `authz.Principal.Tenant` doc updated; `ClaimTenantSlug` doc says auth does not mint it.
- JS `src/verify.ts`: `tenant` from `tenant_id`; new `permissions: string[]`. Doc examples fixed.
- Preserved: the owner's in-flight `permissions_by_service` / `tenant_slug` reading in `authz/adapter.go` is left in place (it only applies when the claim is present).
- Tests: Go `TestVerifyMapsMintedClaims`; JS `verifies a valid access token and maps the claims auth mints (ECO-008)`. Both failed before the fix.
- Left open: the claim-contract doc in maintainerd-auth, and core's `internal/platform/authz` `permissions_by_service` parsing.

## Update 2026-12-02
SDK: `auth.Claims.HasScope` is scope-only again and `HasPermission`/`RequirePermission` were added (ECO-019), which is what this ticket's acceptance asks for. Status unchanged: the open items are in maintainerd-auth (claim-contract doc) and core.

## Fix 2026-11-28 (sweep)
- The claim contract in maintainerd-auth is `docs/integration.md` §5 (ECO-026). It now also names `svc` and states that auth never mints `tenant`, `tenant_slug` or `permissions_by_service`, and that `scope` is not a permission list.

## Fix 2026-12-03
- maintainerd-sdk 8da5fb1 `fix(auth): introspection reads tenant_id and permissions`. Found while writing the contract test: auth's introspection answers `tenant_id` and `permissions` (TOK-007), but `auth.Introspection.Tenant` read `tenant`, so it was always empty. It now reads `tenant_id`, and `Permissions` is added. The JS `introspect()` returns the raw body, so it was not affected. Test: `auth` `TestIntrospectActive` (its fixture now has auth's real shape). It failed before the fix (`subject/tenant = "u1"/""`).
- **Owner action (core)**: core's uncommitted work *adds* `PermissionsByService` parsing of `permissions_by_service` (`internal/platform/authz/authz.go`, `internal/grpcserver/server.go` `SDKVerifyForService`). Auth never mints that claim (`docs/integration.md` §5), so that branch is dead input. Drop it, or keep it only with a comment that it is reserved. Flat `permissions` under the verified `aud` is the contract. The `Scopes` half is ECO-019.

## Update 2026-12-06 (ADR-0006)
- **Deferred**: the only open item (drop core's `permissions_by_service` parsing) is in core, which is not built yet. The claim contract core must follow is [`docs/integration.md`](../../../integration.md) §5 and [`docs/integration/core.md`](../../../integration/core.md) §10: `tenant_id` and flat `permissions` under the verified `aud`.
- Related new gap: IAM-029 (the PDP judges users on role policies only, not on the `permissions` their tokens carry).
