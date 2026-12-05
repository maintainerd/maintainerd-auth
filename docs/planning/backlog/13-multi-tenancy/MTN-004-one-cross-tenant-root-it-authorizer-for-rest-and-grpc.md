# MTN-004: Root-IT cross-tenant access is decided by three different rules, and REST and gRPC disagree on what root IT may do and how narrowly it can be granted

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/handler_tenant.go`, `handler_member.go`, `handler_tenant_grpc.go`, `service_member.go` (`CanManageTenant`, `authorizeManager`), `service_tenant.go` (`DeleteByUUID`), `internal/platform/middleware/grpc_actor.go`, `internal/server/grpc_interceptors.go`, `internal/oauth` signing-key handlers, `internal/app` (new adapter) |
| Standard | MTN-001 items 3 and 6, OWASP ASVS V4.1.3 (least privilege), Keycloak master-realm per-realm admin roles, Cognito IAM resource-level permissions |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
"Root IT may act on tenant X" has three implementations:
- **A.** The caller's token tenant is the root tenant.
- **B.** The caller has a row in the root tenant's `tenant_members`, with any role.
- **C.** The caller's token is a root-tenant token **and** the PDP allows the action on the target's MRN (IAM-013).

REST uses A and B with no per-target grant. Any root principal holding `tenant:update` can manage every tenant. gRPC uses A and C: per-target grants, plus cross-tenant administration of users, IAM, clients and settings. REST forbids that cross-tenant administration outright (`ValidateTenantAccess`). So the same operator has different powers depending on the transport, and REST cannot express "IT team X manages only tenants Y and Z". This is the structural root of MTN-001 item 6 ("one way to authorize cross-tenant access").

## Evidence
A, token tenant == root:
- `handler_tenant.go:136`: list scope.
- `:179`: `GetByUUID` via `isSystemTenantMember`.
- `:448`: `Create`.
- `:619`: `Delete`.
- `:666`: the lifecycle rule.
- `:673-683`: `isSystemTenantMember` compares only `auth.Tenant.TenantID == systemTenant.TenantID`.
- gRPC: `handler_tenant_grpc.go:68-81` (`grpcRequireSystemTenantActor`) and `:135-145` (`grpcCallerTenantScope`).

B, root membership row:
- `service_member.go:724-742`: `CanManageTenant`'s "System-tenant override: members of the system tenant may manage any tenant".
- `:598-621`: `authorizeManager`.
- `service_tenant.go:476-484`: `DeleteByUUID` requires a root `tenant_members` row.

C, per-target PDP grant, gRPC only:
- `handler_tenant_grpc.go:98-109`: `return middleware.GRPCAuthorizeTenant(ctx, target.TenantID)`.
- `platform/middleware/grpc_actor.go:46-67`: used by the user, profile, WIF, IAM and client gRPC resolvers.
- The resource is `mrn:auth:<slug>::tenant/<uuid>` (`server/grpc_interceptors.go`, `grpcCallAuthorizer` Tenant func).

REST has no per-target check at all. For example, `Update` calls `CanManageTenant` and then the service (`handler_tenant.go:501-526`).

Platform-wide root-only operations rely on seeding instead of a root check. The signing-key routes (`internal/oauth/routes.go:283-291`) are gated only by `security:rotate-keys`, which is withheld from regular tenants only at seed time (`setup/seeder/004_permission.go:16-24`).

## Impact
- **No least privilege for root IT on REST.** Every root operator with `tenant:update` can rename, suspend, add owners to, or edit members of every tenant, and nothing can narrow that per tenant. On gRPC the same need is met with MRN grants.
- **Transports diverge.** A root service principal with a grant can administer tenant B's users over gRPC. A root human cannot do it on REST at all, so operators fall back to the "copy yourself into the tenant" membership path (MTN-006). That path hands them a tenant-local super-admin account instead of a scoped, audited grant.
- **Semantics diverge.** A root user who is not in root `tenant_members` passes check A but fails B. The result depends on which check a handler uses, for example `GetByUUID` (A) versus `Update` (B).

## Root cause
Each handler and transport wrote its own cross-tenant check as features were added. IAM-013 added per-target grants on gRPC only.

## Recommended fix
Implement **R2 from TARGET-MODEL.md §2.3** once, and route every cross-tenant decision through it:
```go
// internal/platform/middleware (next to GRPCActor), injected via constructor, no global
type CrossTenantAuthorizer interface {
	Authorize(ctx context.Context, action string, targetTenantID int64) error
}
```
1. Same tenant: allow (same-tenant rules apply).
2. The actor's tenant (from the verified credential) must be the root tenant.
3. The actor must hold `action` (already checked by the route or RPC permission).
4. The PDP must allow `action` on `mrn:auth:<target>::tenant/<uuid>`. This works for users, because users are PDP principals through their roles (3fd1cbd9). Seed the root `super-admin` with resource `*` so today's operators keep their reach.
5. A human actor doing a mutation needs fresh step-up.
6. Return a cross-tenant `Scope` (MTN-005).

Replace A, B and C with it:
- `isSystemTenantMember` and the inline `systemTenant` comparisons in `handler_tenant.go`.
- The root branch of `CanManageTenant` and `authorizeManager`. Keep their "member of the target tenant" branch for same-tenant owner/member rules.
- The membership check in `DeleteByUUID`.
- `grpcRequireSystemTenantActor`, `grpcAuthorizeTenantManagement`, and the body of `GRPCAssertCallerMayActOnTenant` (becomes a call to the authorizer).
- An explicit root check on the signing-key handlers (defence in depth).

Then let REST management handlers accept a cross-tenant target **only** through `/tenants/{tenant_uuid}/…` routes that pass R2. Do not add a header or query parameter.

Preserves:
- The control plane's gRPC behaviour (its policies already grant `*`).
- REST same-tenant behaviour, and strict `ValidateTenantAccess` for same-tenant calls.
- The owner-only lifecycle rules (TEN-003).
- Step-up on every REST write.

**Order:** implement after MTN-005 (it produces the `Scope`) and before MTN-007, MTN-008, MTN-012 and MTN-013, which plug into it.

## Acceptance criteria
- [ ] One function decides every cross-tenant tenant-management call on REST and gRPC. A grep finds no other comparison of a caller's tenant with the root tenant outside it and setup.
- [ ] A root operator whose policy grants `tenant:update` only on `mrn:auth:acme::tenant/*` can update `acme` and gets 403 on any other tenant, on both REST and gRPC.
- [ ] A root principal without a root `tenant_members` row but with permission and grant is treated the same on every endpoint.
- [ ] Signing-key routes refuse a non-root caller even if it holds `security:rotate-keys`.

## Tests to add
- Table test over every tenant REST route and every `TenantService`/`TenantSettingService` RPC: same-tenant member, root with grant, root without grant, regular tenant cross-call. Assert the same outcome per transport.
- `CrossTenantAuthorizer` unit tests: fail closed on a missing PDP, missing root tenant, or zero ids.
- A test that fails when a handler compares `auth.Tenant` with the root tenant outside the authorizer (AST grep in `tests/arch`).

## Related
IAM-001, IAM-013, ARC-001 (row 18 left `grpcAuthorizeTenantManagement` separate), ARC-005, MTN-005, MTN-006, MTN-012, MTN-013, TARGET-MODEL.md §2.3.

## Fix 2026-12-03
**R2, one cross-tenant rule:** `middleware.AuthorizeCrossTenant(ctx, action, target)`.
1. The caller's own tenant may always be named.
2. Otherwise the caller's own tenant must be root (root id from the DB through an app adapter, `internal/app/adapters_cross_tenant.go`).
3. A user must hold `action`.
4. The PDP must allow `action` on `mrn:auth:<slug>::tenant/<uuid>`, asked as the credential's service, else its user.
5. A human mutation needs a fresh step-up.

On success the scope becomes the target with `CrossTenant`. The rule fails closed. Its helpers are `IsRootActor` (create, listing) and `RootITOn` (the platform-only member rules). The policy is installed per request by the REST router and the gRPC interceptor from one instance built in the composition root. It is not a global.

**Replaced:**
- `isSystemTenantMember` and the inline root comparisons in `handler_tenant.go`.
- The root branches of `CanManageTenant` (now "member of target") and `authorizeManager`.
- The root-membership check in `DeleteByUUID`.
- `grpcRequireSystemTenantActor`, `grpcCallerTenantScope`, `grpcAuthorizeTenantManagement`.
- The body of `GRPCAssertCallerMayActOnTenant` (users, profiles, WIF, IAM, clients).
- `GRPCCallAuthorizer.Tenant`.
- The candidates list root check.

REST and gRPC tenant handlers share one gate, `authorizeTenantManagement`. Signing-key routes add `RequireRootTenant`.

**Seed:** setup attaches the `root-tenant-administration` policy (`tenant:*`, `tenant-setting:*` on `*`) to the root `super-admin` role, so today's operators keep their reach. Narrow its resources to scope an IT team.

**Step-up (MTN-012 remainder):** `TestTenantStepUpParity` pairs every mutating TenantService/TenantSettingService RPC with its REST route and requires step-up on both. R2 also demands step-up of a human on any mutating cross-tenant call.

**Core:** Core uses bare service tokens. Its path is unchanged: root service plus PDP, principal = service.

**Tests (fail on the old code):**
- `TestAuthorizeCrossTenant`, `TestRootITOn`, `TestRequireRootTenant`, `TestGRPCAssertCallerMayActOnTenant`.
- `TestCrossTenantPolicy_AsksAboutTheTargetTenant`.
- `TestCrossTenantGrant_SameOutcomeOnRESTAndGRPC`: a grant on one tenant gives 200/OK there and 403/PermissionDenied on another, on both transports, with no member row.
- `TestRootTenantAdministrationDocument`.
- `tests/arch` `TestOnlyTheAuthorizerComparesWithTheRootTenant`. Two data rules are allowlisted.

**Behaviour change:** a root user now needs no root `tenant_members` row, but does need the PDP grant.

**DB:** existing dev DBs need the policy and its attachment. Re-running setup seeding adds them; until then root IT is refused cross-tenant.

**Left open:** `/tenants/{uuid}/…` REST routes for root IT to administer another tenant's users, clients and IAM (a feature beyond this refactor).

## Fix 2026-12-03
**REST cross-tenant administration (the remainder).** `/api/v1/admin/tenants/{tenant_uuid}/…` (Keycloak `/admin/realms/{realm}/…` style) mounts the existing users, clients, roles, permissions, policies, services and APIs route trees a second time behind the new `middleware.CrossTenantRoute`. It resolves the tenant (404 if none), applies `AuthorizeCrossTenant` with `tenant:read` (GET) or `tenant:update` (changes: PDP grant on the tenant's MRN, fresh step-up for a human) and rewrites the scope to the target, so the unchanged handlers act on that tenant. Each route keeps its own permission and step-up guards; route golden: 96 routes added, none changed or lost; all documented in `docs/openapi.yaml` (generated from the same-tenant operations, `rootIT…` operationIds). The user, client and role services' same-tenant actor checks go through `validateActorTenant`, which accepts only a scope `AuthorizeCrossTenant` granted on that tenant (`RootITOn`); same-tenant calls stay strict. The identity-provider service still uses the strict check (its routes are not mounted). Audit: target + root twin (MTN-013).

**Tests:** `TestCrossTenantRoute` (400 / 404 unknown / 404 regular tenant / 403 root without tenant:update on a change / scope rewritten), `TestValidateActorTenant`, real Postgres `TestRootIT_AdministersAnotherTenant` (root IT lists B's users, creates a user that lands in B, audited in B and root; tenant A's owner 404, as for a missing tenant).
