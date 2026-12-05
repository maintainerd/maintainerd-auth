# MTN-005: The request tenant is resolved five different ways and every repository scopes by hand, with no architecture test or real-Postgres test that fails on unscoped tenant access

| Field | Value |
|---|---|
| Status | ✅ Done (RLS phase 2, marked optional, not done) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/user_middleware.go`, `jwt_middleware.go`, `request_tenant.go`, `internal/server/grpc_interceptors.go`, `internal/platform/database` (base repository), every tenant-owned repository, `tests/arch`, `tests/integration` |
| Standard | MTN-001 item 6 and acceptance criterion 5, OWASP ASVS V4.1, multi-tenant isolation guidance (one tenant context per request, enforced centrally) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Today's isolation holds. A sweep of every management package found no unscoped cross-tenant read or write, apart from the existence oracles in MTN-020. But it holds only because every handler, service and repository remembers a manual rule:
- The request tenant comes from five sources (TARGET-MODEL.md §1.2). REST reads `auth.Tenant` from the user context and never compares it with the token's `tenant_id`. gRPC reads only the claim. Anonymous flows mix `client_id`, the untrusted host and the trusted host.
- Repositories filter `tenant_id` by convention (`…AndTenantID`), or load and then compare. The base repository's `FindByUUID`, `UpdateByUUID` and `DeleteByUUID` are unscoped by design.
- No test fails when a new handler or repository forgets. MTN-001 requires one mechanism and an architecture test.

## Evidence
- REST tenant: `user_middleware.go:63-138` stores `uc.Tenant` from the identity. The parsed claim `TenantID` (`jwt_middleware.go:186-208`) is never compared with it.
- gRPC tenant: `grpc_interceptors.go:306-332` (`TenantID: claims.TenantID`). `grpcAuthContext` builds `auth.Tenant` from the claim.
- Unscoped base methods: `internal/platform/database/base_repository.go:72-75`. Callers must "load first with a tenant check" (sweep notes).
- Handlers read `middleware.AuthFromRequest(r).Tenant` directly in every management package (e.g. `client/handler_client.go:86`, `tenant/handler_setting.go`, `user/handler_user.go:177`).
- Existing tests: `internal/tenant/isolation_test.go` covers only `ValidateTenantAccess`. `tests/arch/arch_test.go` has no tenancy rule (`TestOnlyTheMinterMintsAccessTokens`, `TestPlatformImportsOnlyPlatform`, …). `tests/integration` has no cross-tenant route test.
- The schema backstop exists for references (DAT-001 composite FKs), but not for "which tenant may this request touch".

## Impact
No current leak. The risk is regression: every new endpoint is one forgotten `AndTenantID` away from a cross-tenant IDOR, and history shows this happens (IAM-001, TEN-002, TEN-011, TEN-018). Without a central `Scope`, MTN-004's cross-tenant authorizer has nowhere single to put its result. Without a post-auth state check, MTN-003 has to be patched per surface.

## Root cause
No tenancy context type exists. The tenant is a field of `AuthContext` and of `JWTClaims`, read ad hoc, and scoping is a naming convention.

## Recommended fix
Implement **R1 and R3 from TARGET-MODEL.md §2.2 and §2.4**:
1. **`internal/platform/tenancy`** (domain-agnostic): `Scope{TenantID, TenantUUID, IsRoot, ActorTenant, CrossTenant, Status}`, plus `With(ctx, Scope)` and `FromContext(ctx)`.
2. **One writer per transport:**
   - REST: after `UserContextMiddleware`. The scope tenant is the credential's client's tenant; assert it equals the identity's tenant and the `tenant_id` claim, else 401.
   - gRPC: in `authenticateAndAuthorizeGRPC`.
   - Anonymous: in the gate middleware (client owner, with the trusted host agreeing).
   - Load `Status` with it, which MTN-003's post-auth check uses.
3. **Handlers and services read `tenancy.FromContext`.** Migrate package by package. `AuthFromRequest(r).Tenant` stays for the actor only.
4. **`database.TenantScope(tenantID) func(*gorm.DB) *gorm.DB`**, used by tenant-owned repositories. A miss returns 404 (folds in MTN-020).
5. **`tests/arch` rule:** an AST walk of `repository_*.go`. Every exported method on a repository whose model has a `TenantID` field must take a `tenantID`/`Scope` parameter or call `TenantScope`, unless allowlisted with a reason: lookups by global identifier, retention, setup.
6. **`tests/arch` rule:** handlers may not read `.Tenant` from the auth context.
7. **`tests/integration` (real Postgres):** seed two tenants through the harness. Walk the internal router (`chi.Walk`, like `server/stepup_inventory_test.go`) and call every route with tenant A's credential and tenant B's UUIDs. Expect 404/403 and no row changed. A new route fails the walk until it has a fixture.
8. **Optional phase 2:** Postgres RLS policies on tenant-owned tables, using `SET LOCAL maintainerd.tenant_id`.

Preserves: every existing scoped query (they become `TenantScope` call sites), the composite FKs, the user-context cache key, and the trusted-host gate rules.

**Order:** do this first in the structural wave. MTN-004 builds on the `Scope`, and MTN-003's post-auth check can move into `Scope` validation once this lands.

## Acceptance criteria
- [ ] Every authenticated request has exactly one `tenancy.Scope`. A REST credential whose `tenant_id` claim differs from its client's tenant is rejected.
- [ ] `tests/arch` fails when a tenant-owned repository method has no tenant parameter or scope and is not allowlisted. Removing one existing `tenant_id = ?` makes it fail.
- [ ] The real-Postgres route walk covers every internal management route and passes.
- [ ] `docs/features/multi-tenancy.md` describes the single rule.

## Tests to add
As in fix items 5 to 7, plus a unit test that the REST scope writer rejects a claim/client tenant mismatch.

## Related
DAT-001, ARC-001 (row 19 handler-side tenant isolation), ARC-005 (`ValidateTenantAccess` copies), MTN-003, MTN-004, MTN-020, TARGET-MODEL.md §2.2, §2.4.

## Fix 2026-12-03
**R1, one request tenant.** New `internal/platform/tenancy` (`Scope{TenantID, TenantUUID, Status, ActorTenant, CrossTenant}`, `With`, `FromContext`). It is written in one place, `middleware.withPrincipal`, which every transport now goes through when it stores the principal: REST `UserContextMiddleware`, the session-aware `OptionalUserContextMiddleware`, the federated `MultiIssuerAuthMiddleware`, and the gRPC interceptor (`WithAuthContextValue`). The scope tenant is the credential's client tenant. A REST token whose `tenant_id` claim names another tenant is refused with 401 (cache and database paths). The optional middleware treats it as no session. Every handler in every package now reads `tenancy.FromContext` (one commit per package). `GET /account` still reads `auth.Tenant`, because it describes the caller. The R2 cross-tenant rule rewrites the scope.

**R3, one repository scope.** `database.TenantScope(tenantID)` and `TenantScopeOn(table, tenantID)`, applied as GORM scopes, so the tenant term is always the last `WHERE` term. Every hand-written `tenant_id = ?` filter in every repository was converted, one commit per package. The SQL is identical apart from term order and GORM's parentheses, and the sqlmock expectations were updated to match.

**Tests.**
- `tests/arch` `TestHandlersReadTenantFromScope` fails on a handler reading `auth.Tenant`. One entry is allowlisted: `GetAccount`.
- `tests/arch` `TestTenantOwnedRepositoriesUseTenantScope` fails on an exported method of a repository over a tenant-owned model (a model with `TenantID` and `TableName`, `tenants` excluded) that applies no scope, directly or through an unexported helper. The 186 remaining methods are allowlisted, each with its reason: public-identifier lookup, internal-key follow-up, sweep, insert, raw SQL, root-only, catalogue. Removing `TenantScope` from `webhookEndpointRepository.FindByTenantID` made it fail (verified).
- `TestUserContextMiddleware_TenantScope` fails without the claim check (verified with `-overlay`).
- `TestTenantScope` (sqlmock).
- Real Postgres: `tests/integration/repository/tenant_scope_test.go` `TestTenantScope_TenantACannotSeeTenantB` (six tables, scoped finders, scoped write) and `tests/integration/tenant_isolation_test.go` `TestTenantIsolation_ManagementRoutesHideOtherTenants` (tenant A's owner gets 404 on tenant B's client, user and role; B's client is unchanged).

**Preserved:** every query's result set, the composite FKs, the user-context cache key, and the trusted-host gates.

**Left open:**
- The anonymous surface (login, token, gates) still resolves its tenant per flow from `client_id`. It writes no `Scope`.
- The route walk covers 3 representative routes, not every management route.
- The base repository's promoted `FindByUUID`, `UpdateByUUID` and `DeleteByUUID` are outside the rule.
- Postgres RLS (phase 2) is not done.

Docs: `docs/features/multi-tenancy.md`.

## Fix 2026-12-03
**Full route walk:** after rebasing, main already carries the generated real-Postgres matrix (`tests/integration/tenant_isolation_matrix_test.go`, every internal route with an id from the route golden, tenant A's step-up owner against tenant B's rows, no 2xx, same answer as a missing id, B's rows survive), so this branch dropped its own duplicate walk. The matrix covers the new `/admin/tenants` tree, and it caught an existence oracle there and on the tenant/member/settings routes (403 for another tenant vs 404 for a missing one). Main meanwhile fixed the same oracle inside `AuthorizeCrossTenant` (TST-013, NotFound for a non-root caller), so after the final rebase the branch relies on that and dropped its own duplicate checks. Passes.

**Base repository arch rule:** `tests/arch` `TestTenantOwnedRepositoriesPromoteNoUnscopedByUUID` flags every tenant-owned repository that embeds `BaseRepository` and inherits the unscoped `FindByUUID`/`UpdateByUUID`/`DeleteByUUID` without declaring its own. Today's 146 are in `baseRepositoryByUUIDAllowList` (reason `promoted`, ratchet: may only shrink); a new tenant-owned repository fails until it overrides them or is listed with a reason.

**Left open:** the anonymous surface (login, register, token, authorize) still binds its tenant per flow from the `client_id` and the trusted-host gate; I did not add a `Scope` writer there, because no anonymous handler or service would read it (it would be an unused second source). The way to close it is to have those flows read the scope the gate resolves, one flow at a time. Postgres RLS (phase 2) not done.
