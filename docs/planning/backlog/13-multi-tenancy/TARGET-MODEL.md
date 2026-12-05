# Multi-tenancy: current model and target model

Design document for area 13. It implements [MTN-001](MTN-001-owner-requirements-for-the-multi-tenancy-model.md). Reviewed against `maintainerd-auth` `main` @ `9b45c891` (2026-12-03). Line numbers refer to that commit.

Part 1 maps what the code does today. Part 2 is the target: one resolution rule, one cross-tenant rule, one scoping mechanism, one lifecycle and one role model, each with how it is enforced (code, schema, tests). Part 3 says what stays, what moves, and the order to do it in. The findings are MTN-002 onward.

---

## Part 1 — Current model

### 1.1 The root ("system") tenant
- `tenants.is_system = TRUE`. A partial unique index keeps it single, but only among live rows: `uq_tenants_single_system ON tenants (is_system) WHERE is_system = TRUE AND deleted_at IS NULL` (`migration/001_create_tenants_table.go:37`). Nothing in the schema stops the row being updated, soft-deleted or un-flagged.
- Looked up by `tenantRepository.FindSystem` (`internal/tenant/repository_tenant.go:93-103`) and `tenantService.GetSystem` (`service_tenant.go:157`). `SetSystemStatusByUUID` (`repository_tenant.go:132`) can flip the flag and has no caller.
- Created only by setup. Setup is locked once the tenant has left `pending` (TEN-004, `internal/setup/service_setup.go:671`).

### 1.2 How a request's tenant is resolved (five sources today)
| Surface | Source of the tenant | Where |
|---|---|---|
| REST management (port 8080) | The identity behind JWT `sub` plus `client_id`. The client must be in the identity's tenant. The `tenant_id` claim is not read. Cached in Redis under `user:<sub>:<client_id>`. | `platform/middleware/user_middleware.go:63-138`, `user/repository_user.go:216-246` |
| REST self-service (port 8081 `/account`, profile) | Same provider | `server/router.go:285-297` |
| gRPC | Verified `tenant_id` claim (UUID mapped to an id by `shared.TenantRefResolver`) | `server/grpc_interceptors.go:306-332`, `platform/middleware/jwt_middleware.go:186-208` |
| Anonymous credential surface (login, register, token, authorize) | The `client_id`'s owner, plus the trusted host for the gates. Authorize uses the untrusted host first, with the session tenant only as a fallback. | `platform/middleware/request_tenant.go:126-152` (gates), `oauth/service_authorize.go:61-88,285-293` |
| Anonymous discovery | `?domain=<host>` (bootstrap), `/tenant/{name}`, `/public/branding?tenant_id=<internal PK>`, `/clients/public/console?tenant_id=` | `tenant/handler_tenant.go:198-275,346`, `branding/handler_branding.go:113-126` |

### 1.3 How root IT acts on other tenants
There are three definitions of "is root IT", and the transports disagree.

| Check | Means | Used by |
|---|---|---|
| A. Token tenant == system | Any principal whose token is in the root tenant | REST `Create` (`handler_tenant.go:448`), `Delete` (`:619`), list scoping (`:136`), `GetByUUID` and lifecycle rule (`isSystemTenantMember`, `:673-683`); gRPC `grpcRequireSystemTenantActor`, `grpcCallerTenantScope`, `grpcAuthorizeTenantManagement` (`handler_tenant_grpc.go:68-145`) |
| B. Row in root `tenant_members` | Any root member (owner, admin or member) | `CanManageTenant` (`service_member.go:698-746`), `authorizeManager` (`:598-621`), `DeleteByUUID` (`service_tenant.go:471-484`) |
| C. A system token plus a PDP grant on the target's MRN (`mrn:auth:<slug>::tenant/<uuid>`) | Per-target least privilege (IAM-013) | gRPC only: `grpcAuthorizeTenantManagement` (`handler_tenant_grpc.go:98-109`), `GRPCAssertCallerMayActOnTenant` (`platform/middleware/grpc_actor.go:46-67`) |

The route permission is checked in the caller's own tenant: REST `PermissionMiddleware` (`permission_middleware.go:21-50`), gRPC PDP on the token's tenant. `tenant:create` and `tenant:delete` are seeded only in the root tenant (`setup/seeder/004_permission.go:16-24`). `tenant:update` and `tenant:read` are held by every tenant's super-admin.

What root IT can reach:
- **REST:** the tenant record, its status and its members only. Every other management handler uses `auth.Tenant`, which is the caller's own tenant, and the doc calls this "strict isolation" (`ValidateTenantAccess`, `service_tenant.go:546-589`).
- **gRPC:** a root service principal can also act on another tenant's users, profiles, workload identity federations, IAM and clients through `GRPCAssertCallerMayActOnTenant`, and on its settings through `handler_setting_grpc.go`.

So "may root IT administer a tenant's users?" is **no** on REST and **yes, with a grant** on gRPC.

### 1.4 Query scoping
- Repositories take `tenantID` by convention (`FindByUUIDAndTenantID`, `FindPaginated(tenantID)`), or load and then compare `TenantID`. The base repository's `FindByUUID`/`UpdateByUUID`/`DeleteByUUID` are unscoped by design (`platform/database/base_repository.go:72-75`).
- A sweep of every management package found no unscoped cross-tenant read or write today, only existence oracles (MTN-020).
- Schema backstop (DAT-001): composite `(tenant_id, x_id)` foreign keys, and join tables filled by trigger. `tenant_members.user_id` is deliberately not composite.
- No architecture test fails on unscoped access. Isolation tests are unit-level (`internal/tenant/isolation_test.go`). There is no real-Postgres cross-tenant route test.

### 1.5 Lifecycle
| Step | Code | Notes |
|---|---|---|
| Create | `tenantService.Create` (`service_tenant.go:192-276`): slug validation, MRN slug check, seed in the same tx, `tenant.created` event | The caller picks the initial `status` (any of the four) |
| Pending → active | First owner assigned (`service_member.go:169-183`) | |
| Update | `Update` (`service_tenant.go:278-394`): the root's name and status are frozen, status changes go through `SetStatus`, a rename retargets the system client hosts | Now writes only the edited columns (`9b45c891`) |
| Set status | `SetStatusByUUID` (`:396-450`): root refused, sessions and refresh grants revoked unless `active`, cache invalidated | Rule: the owner may (de)activate, only root IT suspends or lifts a suspension (`authorizeTenantLifecycleChange`, `service_member.go:632-653`) |
| Suspended at runtime | Pre-auth status gate (`tenant_status.go:42-47`) | Leaves the tenant's **own console client** open (`app/adapters_tenant_gate.go:61`). The management API has no status gate (MTN-003). |
| Delete | `DeleteByUUID` (`service_tenant.go:452-517`): root refused, actor must be a root member, explicit cascade list (`app/services.go:559-599`), soft-delete | Users are not deactivated and sessions are not revoked (MTN-008). The owner cannot delete. |
| Purge | `retention.go:53-88`: one tx per tenant, four GUCs, `is_system = false` | Hard delete, FK cascade (DAT-006) |

### 1.6 Tenant roles
- `tenant_members.role IN ('owner','admin','member')`, with one live owner (`migration/050:31,73`). `admin` has no behaviour anywhere.
- Owner-only: rename, (de)activate, member role changes, transfer (TEN-003, `service_member.go:391,427`).
- Only root IT adds members. They are **copied from the root tenant's user pool**, password hash included (`CreateByUserUUID` → `EnsureUserInTenant`, `service_member.go:205-289`, `user/service_user.go:2563-2690`).
- Transfer: only the current owner may transfer. It also provisions the new owner **into the root tenant** (`service_member.go:446-456`, MTN-009). Root IT cannot reassign an existing owner (MTN-007).

### 1.7 Tenant-management permissions
`tenant:read|create|update|delete`, `tenant:member:create` (candidate browsing), and `tenant-setting:read|update`, seeded per tenant with a system-only subset (`004_permission.go:16-24,203-211`). The control plane gets `tenant:*` (`013_control_actions.go:35`). REST routes are in `tenant/routes.go:46-98`; every write is step-up gated, enforced by `server/stepup_inventory_test.go`. The gRPC map is in `server/grpc_permissions.go:27-38`, but its step-up list is narrower (`:136-150`, MTN-012).

---

## Part 2 — Target model

### 2.1 Vocabulary
- **Root tenant.** The single tenant with `is_system = TRUE`. It hosts platform IT. It is created by setup and its identity (`name`, `tenant_uuid`, `is_system`), `status` and owner never change after setup. It is never deleted or purged. Keycloak: the `master` realm. Cognito: the AWS account / IAM, not a user pool.
- **Regular tenant.** Every other tenant: an isolated user pool with its own clients, IdPs, roles and policies. Keycloak: a realm. Cognito: a user pool.
- **Root IT.** Any principal (human or service) **of the root tenant** that holds the needed tenant-management permission **and** a grant on the target tenant. Membership rows are not part of the rule.

### 2.2 Rule R1 — one way to resolve the tenant
Every request gets exactly one `tenancy.Scope` in its context, written by one middleware per transport. Handlers and services read only that:

```go
// internal/platform/tenancy (domain-agnostic, no domain imports)
type Scope struct {
    TenantID    int64     // the tenant whose data this request reads and writes
    TenantUUID  uuid.UUID
    IsRoot      bool      // TenantID is the root tenant
    ActorTenant int64     // the caller's own tenant; != TenantID only for cross-tenant calls
    CrossTenant bool      // set only by the R2 authorizer
}
func FromContext(ctx) (Scope, bool)
```

| Surface | How `Scope.TenantID` is set |
|---|---|
| Authenticated REST/gRPC | The credential's tenant: `client.tenant_id` of the token's `client_id`. It must equal the identity's tenant (already enforced by the user-context query) **and** the `tenant_id` claim. A mismatch is 401. |
| Cross-tenant admin | Only from the route's `{tenant_uuid}` (REST `/tenants/{tenant_uuid}/…`) or the gRPC `tenant_id` field, and only through R2. No other request field may name a tenant. |
| Anonymous | The `client_id`'s owner. A host that `ResolveRequestTenantTrusted` recognises must name the same tenant. Untrusted `Origin`/`X-Forwarded-Host` never decide. No `tenant_id`/PK query parameters. |

The tenant row in the scope carries `status`. **Post-auth**, a non-`active` scope tenant is refused unless the operation is in that state's allow-list (2.5). This one check replaces the console carve-outs.

### 2.3 Rule R2 — one cross-tenant (root-IT) authorizer
One function decides every cross-tenant call, for both transports:

```go
// AuthorizeCrossTenant(ctx, actor Principal, target TenantRef, action string) error
1. target == actor tenant                  -> nil (normal same-tenant rules apply)
2. actor tenant must be the root tenant (by id, from the DB/cache, never from the request)
3. actor must hold `action` in the root tenant (route/RPC permission, already checked)
4. PDP: Authorize(actor, action, mrn:auth:<target>::tenant/<uuid>) must allow
   (users are PDP principals through their roles, 3fd1cbd9; a policy resource "*" keeps today's
   broad grant for operators who want it)
5. human actor + mutating action -> fresh step-up (acr=2); service actor -> PDP only
6. on success: Scope{TenantID: target, ActorTenant: root, CrossTenant: true}
7. audit is written to BOTH the target tenant's and the root tenant's log (2.7)
```

- **What R2 unlocks.** With R2, root IT may administer a regular tenant's resources (users, clients, roles, settings) on REST as gRPC already allows, and **only** through it. Same-tenant `ValidateTenantAccess` stays strict. No handler compares `auth.Tenant` with the root tenant itself.
- **Where it lives.** It replaces checks A/B/C in 1.3. It is implemented as an app adapter over the PDP, injected through a constructor. It is not a global (ARC-003).

### 2.4 Rule R3 — one scoping mechanism
- **Code.** Every repository method on a tenant-owned model takes the tenant from `Scope` (or an explicit `tenantID`) and applies `database.TenantScope(tenantID)`, a GORM scope adding `<table>.tenant_id = ?`. An unscoped finder is allowed only for globally unique public identifiers, used before the tenant is known (client identifier at the token endpoint, invite token hash, signed-URL ids), the retention purge, and setup. Each one is listed in an allowlist with its reason. A lookup that misses because of the scope returns **404**, never 403 (no existence oracle).
- **Schema.** Composite `(tenant_id, x_id)` FKs (DAT-001, done), extended to `tenant_members (tenant_id, user_id) → users (tenant_id, user_id)`. A root-row trigger (MTN-011). Optional phase 2: Postgres RLS on tenant-owned tables, with `SET LOCAL maintainerd.tenant_id` from `Scope`, as defence in depth ("better than Keycloak").
- **Tests.** (a) `tests/arch`: an AST walk fails on any exported repository method of a tenant-owned model that has neither a tenant parameter nor `TenantScope` and is not allowlisted, and on any handler that reads `AuthFromRequest(r).Tenant` instead of `tenancy.FromContext`. (b) `tests/integration`, real Postgres: two seeded tenants, and a route inventory walk (like `stepup_inventory_test.go`) calling every management route with tenant A's credential and tenant B's ids, expecting 404 and no row changed.

### 2.5 Lifecycle
```
            setup only                 owner or root IT        root IT only
root:    pending ──► active (frozen)
regular: pending ──(first owner)──► active ◄──► inactive      active|inactive ──► suspended ──► active|inactive
         any regular state ──(owner or root IT, tenant:delete, step-up)──► deleted (soft) ──(retention job)──► purged
```
| State | End-user login | Tenant's own console and management API | Root IT | Existing sessions |
|---|---|---|---|---|
| pending | no | no (no owner yet) | yes | n/a |
| active | yes | yes | yes | kept |
| inactive (owner switch) | no | **owner/admins yes**, to reactivate | yes | revoked |
| suspended (platform) | no | **no** | yes, from the root console | revoked |
| deleted | no | no | read-only listing; no restore API | revoked, users deactivated |
| purged | — | — | — | rows gone (FK cascade) |

- Create always starts `pending`. Request `status` is ignored, or must be `pending`.
- A slug freed by rename or delete is reserved (tombstoned) for the retention period (MTN-018).

### 2.6 Roles
- **owner.** Exactly one live owner per regular tenant. It holds `super-admin` inseparably (already enforced). It can rename, (de)activate, change roles, transfer and delete its tenant.
- **member.** Belongs to the tenant. What a member may do comes only from IAM roles. `admin` is dropped from the CHECK or given a definition (MTN-006).
- **Transfer.** The owner transfers to an active member, in one transaction (already done).
- **Recovery.** Root IT holding `tenant:update` plus a grant on the target may **reassign** ownership of a regular tenant, with step-up, an audit row in both tenants, and a notice to the old owner (MTN-007).
- **Root tenant owner.** Set by setup and not changeable by any API (MTN-011).
- **Member accounts are tenant-local.** Copying root accounts with their password hash stops being the only way in (MTN-006). Root IT reaches a tenant through R2, not through copied accounts.

### 2.7 Audit and events
Every R2 call writes the management audit row to the target tenant (the tenant sees who changed it) **and** to the root tenant (root IT has a complete trail). Both rows carry the actor's tenant and user so the actor name resolves. `tenant.*` integration events are also emitted to the root tenant. `tenant.deleted` is emitted before endpoints are cascaded (MTN-013).

### 2.8 Mapping to Keycloak and Cognito
| Element | maintainerd target | Keycloak | Cognito |
|---|---|---|---|
| Root tenant | `is_system` row, frozen after setup | `master` realm (cannot be deleted) | AWS account |
| Regular tenant | tenant row + its pool | realm | user pool |
| Cross-tenant admin | R2: root principal + permission + per-tenant MRN grant + step-up | master-realm users with `<realm>-realm` client roles (`manage-users`, `view-realm`, …) | IAM policies on `cognito-idp:*` with a pool ARN |
| Tenant resolution | `Scope` from the client/credential; host must agree | realm in the URL path `/realms/{realm}` | pool id in the issuer and endpoint |
| Token issuer and keys | **per-tenant `iss`** (MTN-002), keys may stay shared at first | per-realm `iss` and per-realm keys | per-pool `iss` and JWKS |
| Disable | `suspended` (platform) / `inactive` (owner) | realm `enabled=false` | n/a (delete or IAM deny) |
| Delete | soft-delete, then purge after retention | realm delete (immediate) | pool delete (deletion protection flag) |
| Owner | `tenant_members.role=owner` + `super-admin` | realm admin user | n/a |
| Isolation | composite FKs + scoped repos + arch test (+ RLS) | per-realm queries | separate pools |

---

## Part 3 — What stays, what moves, and the order

### Keeps working as is
- Host bootstrap and subdomain addressing (`shared.ResolveTenantHost`). The trusted-host gates (TEN-001). Composite FKs (DAT-001). The purge (DAT-006).
- The root's name and status freeze and setup lock (TEN-004). Owner/member split and transfer (TEN-003). Session revocation on status change (TEN-010). Cache invalidation (DAT-009).
- The gRPC tenant boundary and MRN grants (IAM-001, IAM-013). REST step-up inventory (ARC-001).

### Moves
| From | To |
|---|---|
| `isSystemTenantMember`, `auth.Tenant.TenantID != systemTenant.TenantID` checks in `handler_tenant.go`, `CanManageTenant`'s root branch, `authorizeManager`'s root branch, `DeleteByUUID`'s membership check, `grpcRequireSystemTenantActor`, `grpcAuthorizeTenantManagement`, `GRPCAssertCallerMayActOnTenant` | one `AuthorizeCrossTenant` (R2), in `internal/platform/middleware` next to `GRPCActor`, with an app adapter over the PDP |
| `auth.Tenant` reads in every management handler | `tenancy.FromContext(ctx).TenantID` (R1) |
| Console carve-out in the status and maintenance gates (`adapters_tenant_gate.go:61`) | the post-auth state allow-list (2.5): `inactive` and maintenance allow the tenant's console; `suspended` does not |
| Per-repository hand-written tenant filters | `database.TenantScope` + arch test (R3) |
| Audit `logAudit(r, tenant.TenantID, …)` in tenant handlers | `auditlog.RecordCrossTenant` (both tenants) |

### Implementation order
Tickets that touch disjoint files can run in parallel. The numbers are ticket ids.

1. **Wave 1, in parallel. These are independent security fixes that also fit the target model:**
   - MTN-002 (issuer/audience: `oauth`, `iam/service_api.go`, `jwt`).
   - MTN-003 (suspension: `middleware/tenant_status.go`, `app/adapters_tenant_gate.go`, `server/router.go`).
   - MTN-010 (root registration: `secpolicy` defaults/seeder, `authn/service_register.go`).
   - MTN-014 (`idp/repository_provider.go`, multi-issuer).
   - MTN-015 (`authn` throttle keys).
   - MTN-016 (`branding/handler_branding.go`).
   - MTN-017 (`oauth/service_authorize.go`).
   - MTN-019 (`middleware/rate_limit.go`).
   - MTN-020 (`mfa`, `event`, `client` error mapping).
2. **Wave 2, structural, in order:**
   - MTN-005 (R1 `Scope` + R3 scoping + arch test + integration harness) first, because everything else plugs into `Scope`.
   - Then MTN-004 (R2 authorizer).
   - MTN-011 (root immutability: schema + test) can run alongside MTN-004. It touches migrations and `service_tenant.go` only.
3. **Wave 3, on top of R2, one at a time inside `internal/tenant`:** these share `service_member.go`/`service_tenant.go`/`handler_tenant*.go`, so run them in sequence, in this order:
   - MTN-012 (gRPC step-up; mostly `server/grpc_permissions.go`, can start in wave 1).
   - MTN-013 (audit/events).
   - MTN-008 (owner delete + delete completeness).
   - MTN-007 (root-IT ownership recovery).
   - MTN-009 (transfer stops writing into root).
   - MTN-018 (slug tombstones, create status).
   - MTN-006 (tenant-local membership model, last, because it is the largest behaviour change).
4. **Docs.** Update `docs/features/multi-tenancy.md` from this file when wave 2 lands (MTN-001 acceptance criterion 1).

### Open questions for the owner
- Root tenant owner recovery when the only root owner loses access: a CLI break-glass (`cmd/server` subcommand with DB access) or nothing? The target model says no API.
- Per-tenant signing keys (full Keycloak parity) or per-tenant issuer with shared keys (enough to stop MTN-002)? The recommendation is the issuer first, and keys later.
- Should deletion be immediate-purge-capable (Keycloak) or always retained 30 days (today)? The target keeps 30 days, with an explicit "purge now" for root IT only.
