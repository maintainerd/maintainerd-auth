# MTN-003: A suspended tenant's own admins can still sign in to its console and use the whole management API, and session-less credentials of a suspended tenant keep working

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/tenant_status.go`, `internal/platform/middleware/maintenance.go`, `internal/app/adapters_tenant_gate.go`, `internal/server/router.go` (internal router), `internal/platform/middleware/user_middleware.go` |
| Standard | OWASP ASVS V4.1 (access control enforced server-side on every request), Keycloak realm `enabled=false` |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Suspension is a platform action that only root IT may set or lift (TEN-003). Two gaps undo it:
- **The pre-auth status gate exempts the suspended tenant's own console client.** So after `SetStatus` revokes every session, the tenant's admins sign straight back in through their console.
- **Nothing after authentication checks the tenant's status.** The internal management router has no status gate, and `UserContextMiddleware` checks only the user's status.

A suspended customer keeps administering its users, clients, roles, IdPs, webhooks and settings, and can export its data, while the platform believes it is suspended. Credentials with no session (`client`, `service`, device, CIBA, exchange) are also never re-checked.

## Evidence
The console client is marked as the operator path (`internal/app/adapters_tenant_gate.go:61`):
```go
Console: row.IsSystem && row.Name == shared.SystemClientNameAuthConsole,
```

The status gate skips it (`internal/platform/middleware/tenant_status.go:42-43`):
```go
for _, t := range tenants {
	if !t.Console && !strings.EqualFold(strings.TrimSpace(t.Status), shared.StatusActive) {
```

Only root IT can lift a suspension (`internal/tenant/service_member.go:641-642`), and root IT works from the **root** tenant's console. So the regular tenant's console exemption serves only the suspended tenant itself.

The internal management router has no status middleware (`internal/server/router.go:36-41,86-133`: JWT, user context, the tenant rate limit, the permission check). `UserContextMiddleware` refuses only inactive *users* (`user_middleware.go:117,152-158`). `FindBySubAndClientID` does not read `tenants.status` (`internal/user/repository_user.go:216-246`).

Session-less credentials are not session-checked (`internal/platform/middleware/session_middleware.go:61-67`), so `revokeTenantSessions` (`internal/tenant/repository_tenant.go:158-165`) does not reach them.

## Impact
Root IT suspends tenant B for non-payment or abuse. `revokeTenantSessions` logs everyone out. B's admin opens `b.console.<host>`, signs in (the gate lets the console client through), and keeps full management access: creating users and machine clients, reading users, exporting data, changing settings. Machine credentials minted before the suspension keep calling APIs until they expire. The console and docs say all access ends on suspension.

## Root cause
The console carve-out was designed for maintenance and the owner's own `inactive` switch, where the tenant's operators must reach the console to undo it. It was applied to every non-active state, including the platform-only `suspended` and `pending`. Status is enforced only on the pre-auth credential surface, not per request.

## Recommended fix
1. **Narrow the exemption by state.** `Console` exempts only `inactive`, which the owner set and the owner lifts. `suspended` and `pending` are never exempt.
   - The maintenance gate keeps its console exemption unchanged.
   - Do it in `AuthEndpointTenantStatusMiddleware`, or by having the resolver return the state, so the rule lives in one place.
2. **Add a post-auth tenant-state check** that runs once per request after the tenant is resolved (in `UserContextMiddleware`, or later as `Scope` validation in MTN-005):
   - `suspended` and `pending`: 403 `tenant_unavailable` on every route of that tenant.
   - `inactive`: allow only the tenant's console client.
   - Cross-tenant root-IT calls are judged on the *actor's* tenant and are unaffected.
   - Read the status with the cached user context; DAT-009 already invalidates it on status change.
3. The same check covers session-less credentials (client, device, exchange), because it runs for every authenticated principal.

Preserves: the owner's ability to deactivate and reactivate from their console (TEN-003), maintenance console access, root IT's management of a suspended tenant, and the fail-closed resolver behaviour.

## Acceptance criteria
- [ ] Login with the suspended tenant's console client returns 403 `tenant_unavailable`. The same login on an `inactive` tenant succeeds.
- [ ] A still-valid management credential of a suspended tenant gets 403 on every internal management route.
- [ ] A `client_credentials` credential of a suspended tenant is refused on every authenticated route.
- [ ] Root IT can still read, update and reactivate the suspended tenant.

## Tests to add
- `tenant_status_test.go`: a console client on a `suspended` tenant is blocked, and on an `inactive` tenant it passes.
- Router-level test: a management route with a cached user context whose tenant is `suspended` returns 403.
- Integration (real Postgres): suspend → console login refused → reactivate by root IT → login works.

## Related
TEN-003, TEN-010, TEN-001, DAT-009 (cache invalidation on status change), MTN-005 (post-auth `Scope` state check), TARGET-MODEL.md §2.5.

## Fix 2026-12-03
Commit `fcade7ed`. Lead decision applied (Keycloak realm `enabled=false`): a suspended or inactive regular tenant admits no sign-in, its own console and admins included. Root-tenant IT manages it from the root console. The root tenant cannot be suspended (unchanged).

- Pre-auth gate (`middleware/tenant_status.go`): the console client/host exemption is gone. The maintenance gate keeps its console exemption. `requestClientIDs` also reads the `sub` of a `client_assertion` (RFC 7523), because the token endpoint authenticates a private_key_jwt client without `client_id`, and the gate used to see no client on such a request.
- Post-auth: `authctx.AuthTenant.Status` is filled from the identity's tenant row. `UserContextMiddleware` refuses a principal whose own tenant is not active (403 `tenant_unavailable`), from the DB and from the cache (a status change bumps the tenant's cache generation, DAT-009). `OptionalUserContextMiddleware` (authorize) treats it as no session.
- Session-less credentials: new `middleware.TenantStatusReader` + `TokenTenantActive` (fails closed), implemented by the app's tenant gate resolver (`TenantStatusByID`). The gRPC interceptor and the REST PDP route (`/authorize`, `/services/me/policy-bundle`, via `TokenTenantStatusMiddleware`) refuse a token whose `tenant_id` names a non-active tenant.
- Preserved: root IT's cross-tenant management (checks use the caller's own tenant; root is always active), maintenance console access, session/refresh revocation on status change, fail-closed resolver.
- Changed behaviour: an owner who deactivates their tenant can no longer reactivate it themselves; root IT does (per the lead decision).
- Tests (all fail without the fix, proven with `-overlay`): `TestAuthEndpointTenantStatus` (console host/client gated when suspended/inactive/pending, client-assertion case), `TestAuthEndpointTenantStatus_KeyedOnClientNotHost`, `TestUserContextMiddleware_RefusesNonActiveTenant`, `TestTokenTenantStatusMiddleware`, `TestGRPCInterceptors_BasicBranches/service_token_of_a_non-active_tenant_is_refused`, `TestTenantGateResolver/status_by_id_*`, `TestToUserContext` (status mapped), integration `TestTenantSuspension_LocksOutTheTenantButNotRootIT` (real Postgres: suspend → console login refused and session-less credential 403 → root IT reads and reactivates → owner signs in).
- Also repaired two tests already broken at `1616fa65`: `iam/policy_evaluator_property_test.go` compared a `Decision` with `==`; `server/route_authz_table_test.go` `pendingReview` still listed routes that are now step-up gated. Route golden regenerated.
- Docs: `docs/features/multi-tenancy.md` (status gate section).
