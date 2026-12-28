# Multi-Tenancy

> Every account, credential, role, client, and policy in maintainerd-auth is owned by exactly one tenant; a singleton **system tenant** is the root that provisions and manages the rest, and tenants are addressed by a DNS-safe subdomain slug.

| | |
|---|---|
| **Status** | Implemented |
| **Code** | `internal/tenant` (lifecycle, members, settings), `internal/shared` (host ↔ tenant resolution, id↔uuid), `internal/secpolicy` (IP restriction rules), `internal/platform/middleware` (request-tenant, IP restriction, maintenance, status gates) |
| **Endpoints** | Public reads: `GET /api/v1/tenant`, `GET /api/v1/tenant?domain=<host>` (bootstrap), `GET /api/v1/tenant/{name}`. Management (`/api/v1/tenants…`, `/api/v1/tenant-settings…`, `/api/v1/ip-restriction-rules…`) + gRPC `TenantService` |
| **Storage** | `tenants`, `tenant_members`, `tenant_settings`, `ip_restriction_rules` (migrations `001`, `050`, `003`, `055`) |
| **Config** | `APP_FRONTEND_IDENTITY_HOSTNAME`, `APP_FRONTEND_CONSOLE_HOSTNAME` (system-tenant base hosts); per-tenant JSONB config in `tenant_settings`; per-tenant `ip_restriction_rules` |

## Overview

maintainerd-auth is multi-tenant by construction: the `tenants` table is the top of the ownership tree, and virtually every other domain table carries a `tenant_id`. A tenant is identified two ways:

- **Internally** by `tenant_id` (a bigint PK) used for every scoping join.
- **Externally** by `tenant_uuid` (opaque) and by `name` — a **DNS-safe subdomain slug** that is also the tenant's address on the frontend (`{name}.{base-host}`).

Exactly one tenant has `is_system = true`: the **root tenant** ("system tenant" in code). It owns this maintainerd-auth install and is run by platform IT, like Keycloak's `master` realm. It is created by setup, it is never deleted, and its identity (`name`, `tenant_uuid`, `is_system`), status and owner never change after setup: the Go guards (`tenant.refuseSystemTenantChange`) give the API errors, and triggers on `tenants` and `tenant_members` (migrations `001`, `050`) hold it below the API (MTN-011). Its public self-registration is closed by default (MTN-010).

Every other tenant is a **regular tenant**: a customer or an app, an isolated user pool with its own clients, IdPs, roles and policies, like a Keycloak realm or a Cognito user pool. Its accounts, including its owner and members, are accounts of that tenant (MTN-006).

Tenant isolation is **strict**, by one rule for each concern: one request tenant (R1, `tenancy.Scope`), one repository scope (R3, `database.TenantScope`), and one cross-tenant rule (R2, `middleware.AuthorizeCrossTenant`). Root IT (a root-tenant principal holding the permission and a PDP grant on the target) is the only caller that reaches another tenant, and only through R2: REST `/api/v1/admin/tenants/{tenant_uuid}/…` and the tenant routes, gRPC the `tenant_id` field. Everyone else gets the 404 of a missing record.

## How it works

### Addressing and request-tenant resolution

1. Multi-tenancy is **subdomain-based**. The system tenant is served from the bare configured host (e.g. `auth.maintainerd.local`); every other tenant is served from `{name}.{host}` per surface — identity (hosted login) and console (admin) (`shared.FrontendURL`, `internal/shared/frontend.go`).
2. The inverse, `shared.ResolveTenantHost` (`internal/shared/frontend.go`), takes an incoming host and returns `(surface, slug, isSystem, ok)`. It strips the configured base host: an exact match → system tenant; a single-DNS-label prefix + `.` + base → a regular tenant whose slug is that prefix. Bases are checked longest-first so a shorter base can't shadow a longer one.
3. `RequestTenantMiddleware` (`internal/platform/middleware/request_tenant.go`) derives the request's tenant from the request itself — trying `Origin`, then `X-Forwarded-Host`, then `Host` — and stores it in context. This makes the **request host authoritative** for tenant binding, closing the hole where an external app drives a `client_id` from tenant A while the browser is on tenant B's subdomain.
4. For security decisions (pre-auth IP restriction, maintenance, status gates), `ResolveRequestTenantTrusted` (`request_tenant.go`) trusts forwarded host headers **only** from a trusted proxy; direct-to-origin, only the real `Host` is honored, so a forged `X-Forwarded-Host` can't select a different (unrestricted) tenant.

### Root IT administering another tenant (REST)

Keycloak master-realm style: `/api/v1/admin/tenants/{tenant_uuid}/` mounts the same users, clients, roles, permissions, policies, services and APIs routes as the caller's own tenant (MTN-004). `middleware.CrossTenantRoute` resolves the tenant (404 if none) and applies `AuthorizeCrossTenant` with `tenant:read` for reads and `tenant:update` for changes (root-tenant caller, PDP grant on the tenant's MRN, fresh step-up for a human change); the request scope becomes the target, so the unchanged handlers and services act on it, and each route still checks its own permission. The services' same-tenant checks (`validateActorTenant`) accept only that granted scope. Audit rows land in the target and the root (MTN-013). A regular tenant's caller gets 403.

The real-Postgres walk `TestTenantIsolation_EveryManagementRouteWalk` calls every internal route that names a record (read from the route/authz golden, so a new route is walked automatically and fails until it has a fixture) with tenant A's step-up owner token and tenant B's ids: none answers 2xx and none of B's rows changes. `tests/arch` `TestTenantOwnedRepositoriesPromoteNoUnscopedByUUID` lists the tenant-owned repositories that inherit the base repository's unscoped `FindByUUID`/`UpdateByUUID`/`DeleteByUUID`; the list may only shrink.

### One tenant per request (R1) and one scoping mechanism (R3)

- **R1, the request scope.** Every authenticated request carries exactly one `tenancy.Scope` (`internal/platform/tenancy`). It is written in one place, `middleware.withPrincipal`, which every transport goes through when it stores the principal: the REST user context, the session-aware and federated REST paths, and the gRPC interceptor. The scope tenant is the credential's tenant: the tenant of the client the identity authenticated through. A REST token whose `tenant_id` claim names another tenant is refused (`401 invalid_token`). Handlers and services read `tenancy.FromContext(ctx)`; the auth context's `Tenant` describes the caller only (for example `GET /account`). `tests/arch` (`TestHandlersReadTenantFromScope`) fails on a handler that reads `auth.Tenant`. On the anonymous credential surface (login, register, password reset, magic link, SMS, OAuth, federation), the pre-auth gates write the scope instead (`withAnonymousScope`, `middleware/request_tenant.go`): the tenant that owns the `client_id` the request names, with no actor (`ActorTenant` 0, so no cross-tenant rule can pass). A request naming clients of two tenants gets no scope, and a principal's scope written earlier is kept. The flows still load the client row they need, whose tenant is the scope's by construction; the identifier throttles read the scope.
- **R3, the repository scope.** A repository method on a tenant-owned table (a model with a `TenantID` field) scopes its query with `database.TenantScope(tenantID)`, or `TenantScopeOn(table, tenantID)` in a join. GORM applies it when the statement runs, so the tenant condition is always the last `WHERE` term. A row hidden by the scope is a miss and the handler answers 404, never 403. `tests/arch` (`TestTenantOwnedRepositoriesUseTenantScope`) fails on an exported method that neither applies the scope (directly or through an unexported helper) nor appears in `tests/arch/tenancy_allowlist_test.go` with its reason: lookups by a public identifier before the tenant is known, follow-ups by an internal key the caller loaded through a scoped finder, workers and retention sweeps, inserts, raw SQL keyed on the tenant, root-only reads and the global event catalogue.
- **R2, the one cross-tenant (root IT) rule.** `middleware.AuthorizeCrossTenant(ctx, action, targetTenantID)` decides every call on a tenant other than the caller's own, on REST and gRPC alike: (1) the caller's own tenant needs no grant; (2) otherwise the caller's own tenant must be the root tenant (from the database, never the request); (3) a user must hold `action` themselves; (4) the PDP must allow `action` on `mrn:auth:<slug>::tenant/<uuid>`, asked as the credential's service, else its user (users are PDP principals through their roles); (5) a human changing state needs a fresh step-up. On success the request scope becomes the target, marked `CrossTenant`. `IsRootActor` (create, the listing) and `RootITOn` (the platform-only member rules) are its two helpers. Root-tenant membership rows play no part. Setup attaches the `root-tenant-administration` policy (`tenant:*`, `tenant-setting:*` on `*`) to the root super-admin role; narrow its resources to give an IT team only some tenants. The tenant handlers (REST and gRPC) go through one gate, `authorizeTenantManagement`: a member of the target tenant under the same-tenant rules, anyone else through R2. The gRPC user, profile, IAM, client and workload-identity resolvers use it through `GRPCAssertCallerMayActOnTenant`. The signing-key routes also require the root tenant (`RequireRootTenant`). `tests/arch` (`TestOnlyTheAuthorizerComparesWithTheRootTenant`) fails on any other comparison with the root tenant's id. `internal/server` `TestTenantStepUpParity` pairs every mutating tenant RPC with its REST route and requires step-up on both.
- **Proof on Postgres.** `tests/integration/repository/tenant_scope_test.go` and `tests/integration/tenant_isolation_test.go` show that tenant A's queries and management calls never see or change tenant B's rows.

### Frontend bootstrap (the composite init call)

The hosted login/console apps boot before any authentication via `GET /tenant?domain=<host>` (`TenantHandler.GetDefault` → `getBootstrap`, `internal/tenant/handler_tenant.go`):

1. `ResolveTenantHost(domain)` maps the host to `(surface, slug, isSystem)`.
2. The tenant is loaded (`GetSystem` if system, else `GetByName(slug)`).
3. The response (`TenantBootstrapResponseDTO`, `internal/tenant/types.go`) carries the public tenant projection, the resolved `surface`, canonical `identity_url` / `console_url`, public password + registration policy, active branding, the seeded system client for that surface, its federated `connections`, and `magic_link_enabled`. Client/connection lookups are **best-effort** — a miss degrades to password-only login rather than failing the bootstrap.

Without `?domain`, `GET /tenant` returns the **system tenant** public projection; `GET /tenant/{name}` returns any tenant's public projection (`toPublicResponse`, `handler_tenant.go`). All three are unauthenticated and expose only public fields.

### Tenant lifecycle

- **Create** (`tenantService.Create`, `service_tenant.go`) — only system-tenant members may call it (enforced in the handler, `handler_tenant.go`, and on the gRPC surface). The `name` is validated as a DNS slug and rejected if reserved (below). Inside one transaction it creates the row, runs the per-tenant baseline **seed** (roles, permissions, client, IdP, branding, …) when a seeder is wired, and emits `tenant.created`. Seeding requires a transactional unit of work — the whole tenant is provisioned or not created at all. A tenant is **always created `pending`**; a `status` in the request is ignored (MTN-018).
- **Slug reservation (MTN-018)** — a slug released by a rename or a delete is recorded in `tenant_slug_history` (migration `082`) and reserved for `SlugReservationPeriod`, **30 days** (the purge period), so old links, emails and bookmarks never reach another organisation's login page. Create and rename refuse a reserved slug with 409, except the tenant that released it, which may take it back. The retention job prunes expired rows.
- **Ownership → active** — a new tenant starts `pending` and becomes active when its first **owner** joins. Root IT invites the owner's email (`POST /tenants/{uuid}/members/invites` `role=owner`); the invitee registers an account **in that tenant** from the emailed link (the pending tenant's status gate admits only `/register/invite`), and the same transaction creates the `owner` membership, grants `super-admin` and flips the tenant to `active` (MTN-006). Root IT can also make an existing account of the tenant its owner (`POST …/members`).
- **Update / SetStatus** (`service_tenant.go`) — authorized via `CanManageTenant` (member of the target tenant **or** the system tenant), then the owner rule (TEN-003, `authorizeTenantLifecycleChange`, shared by REST and gRPC): changing the subdomain `name` or the `status` (deactivate/reactivate) is an **owner** action; a plain member holding `tenant:update` may still edit `display_name` and `description`. `suspended` and `pending` are platform states: only a system-tenant actor sets them or lifts a suspension, so a suspended tenant cannot reactivate itself. System-tenant actors keep every change. Both routes require **step-up** (`internal/tenant/routes.go`).
- **Delete** (`service_tenant.go` `DeleteByUUID`, MTN-008) — the tenant's **owner** deletes its own tenant, and root IT deletes another tenant through the cross-tenant rule (`authorizeTenantDelete`, shared by REST and gRPC); a member holding `tenant:delete` cannot. Step-up applies and the tenant's name must be typed again (`confirm_name`). The **system tenant can never be deleted**. In one transaction: `tenant.deleted` is emitted (also to the root), every user of the tenant is set `inactive` and every session and refresh token is revoked, `DeleteTenantCascade` soft-deletes the tenant-scoped children, and the tenant row is soft-deleted.
- **Controlled instances (TEN-017)** — with `CONTROL_PLANE_ENABLED`, core owns tenant lifecycle. REST create, rename, status change and delete answer 403 `tenant_managed_by_controller` (auth's console shows them read-only). Over gRPC (mTLS) the PDP admits a lifecycle RPC only from a service whose policy grants it, which is the control policy setup attaches to the registered controller; a delegated call also needs the user to hold the permission, and `SetTenantStatus`/`DeleteTenant` need that user and a fresh step-up. So core deletes a controlled tenant, and sets any status, for a person signed in to core. For billing, core's own token suspends and reactivates a tenant through `SetTenantBillingStatus` (`tenant:status:billing`, `suspended` or `active` only, a required `reason` in the audit row, IAM-033). Display name, description, members and settings stay with the tenant's people. Standalone instances are unchanged.
- **Retention purge** (`internal/tenant/retention.go`) — a background runner hard-deletes soft-deleted **non-system** tenants after a retention period (default 30 days, 24 h interval). The purge runs in one transaction that sets two transaction-local GUCs so the `ON DELETE CASCADE` can pass the append-only audit tables' immutability triggers.

### Members and roles

`tenant_members` binds a `user_id` to a `tenant_id` with a `role` of `owner`, `admin`, or `member` (CHECK constraint, migration `050`). The member is an **account of that tenant** (composite FK `(tenant_id, user_id) → users`, MTN-006), like a Keycloak realm admin or a Cognito pool user. A live tenant has **at most one owner** (partial unique index `uq_tenant_members_one_owner`). Roles: the **owner** owns the tenant (rename, (de)activate, role changes, ownership transfer, delete); an **admin** administers the tenant: they get its `super-admin` role with the membership and lose it with it (MTN-024), and manage members (invite, add an account of the tenant, remove a non-owner member); only the owner, or root IT from the root console, makes somebody an admin; a **member** only belongs. Root IT, through the cross-tenant rule, keeps every member action and alone assigns a first owner. Members join by invite (`POST …/members/invites`, `internal/invite`, tenant-local account) or, when they already have an account in the tenant, by `POST …/members`. Root IT may also add a **platform operator** from the root tenant: the operator gets an account in the tenant **without the root password** (set-password link or federation). `tenant:create` stays root-only.

**Ownership recovery (MTN-007).** Root IT granted a regular tenant by the cross-tenant rule (`tenant:update`, step-up) may reassign its owner with `PATCH …/members/{uuid}/role` `{"role":"owner","reason":"…"}` (gRPC `UpdateTenantMemberRole.reason`). The reason is required. In one transaction the old owner becomes a member and loses `super-admin`, the target gains both, and `tenant_member.ownership_reassigned` (payload `reason`) is emitted to the tenant and the root; both users' cached access is invalidated and the previous owner gets a security notice. The root tenant's owner is never reassigned.

- A member is an account of the tenant: invited by email (`POST …/members/invites`) or added from the tenant's own users (`POST …/members`). `CreateByUserUUID` answers 404 for another tenant's user; the one exception is root IT adding a platform operator, who gets an account of the tenant without the root password (MTN-006).
- **Ownership transfer** (`UpdateRole`, `service_member.go`) is the only way to change an owner (direct demote/removal is blocked). It atomically demotes the old owner to `member`, revokes their `super-admin`, promotes the target, grants `super-admin`, and emits `tenant.ownership_transferred`, all in one transaction. The **current owner** transfers it; root IT may reassign it for recovery (below). The new owner's account stays in its own tenant: nothing is copied into the root tenant (MTN-009). The target must be an existing **active** member of the same tenant, and the system tenant's ownership is not transferable. REST `PATCH …/members/{uuid}/role` with `role=owner` and gRPC `UpdateTenantMemberRole` are both step-up gated.
- Every member **mutation** route is step-up gated (`routes.go`): adding/promoting an owner grants tenant-wide super-admin, and removal strips access — as privileged as a tenant rename.

### Tenant-scoped runtime settings

`tenant_settings` holds one JSONB row per tenant with three config sections — `rate_limit_config`, `audit_config`, `maintenance_config` — auto-created with defaults on first read (`getOrCreate`, `service_setting.go`). Updates **merge** incoming keys over the stored JSONB rather than replacing the column, so saving one console form never drops another form's keys (`service_setting.go`). These feed public-port middleware:

- **Maintenance** (`middleware/maintenance.go`) — when a tenant's window is active, requests get `503 maintenance_mode` (with `Retry-After` when a scheduled end is known). Health probes are excluded. A pre-auth variant gates the credential and OAuth surface for the tenant the request authenticates against; a sign-in to the tenant's console stays open (the console client, also on the identity host, and the console host), and whoever holds `tenant-setting:update` passes, so operators can always reach the console to lift it. The tenant's own request limit makes the same exception (TEN-033).
- **Rate limit** — `TenantRequestRateLimitMiddleware` consumes `rate_limit_config` (Redis-backed). Budgets are keyed by tenant and chi route pattern (`/api/v1/users/{user_uuid}`), never the raw path; `endpoint_overrides` match the pattern, or the literal path. On the management API, `ManagementTenantRateLimitMiddleware` runs first: a platform ceiling per tenant and route pattern (`MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE`, default 600) that a tenant cannot disable or exempt IPs from (MTN-019).
- **IP restriction** — see below.

### IP restriction

`ip_restriction_rules` are tenant-scoped `allow`/`deny` rules over an `INET` address (IPv4/IPv6/CIDR), managed via CRUD under `/ip-restriction-rules` (`internal/secpolicy/routes.go`). Two middlewares enforce them (`middleware/ip_restriction.go`):

- **Post-auth** (`TenantIPRestrictionMiddleware`) uses the session's `auth.Tenant` and **fails open** on a cold load error — an authenticated user mid-session isn't ejected by a store blip.
- **Pre-auth** (`AuthEndpointIPRestrictionMiddleware`) covers the credential surface (login, register, reset, SMS, magic link, recovery) and the whole `/oauth` surface (token, PAR, device authorization, CIBA, authorize). It enforces the rules of **every tenant the request names**: the owner of each `client_id` it carries (HTTP Basic, query, form or JSON body) plus its trusted subdomain tenant (`gateTenants`, `middleware/request_tenant.go`). Keying on the host alone let any caller off the tenant's subdomain skip it (TEN-001). It **fails closed** (`503`) when a tenant or its rules can't be loaded — a tenant that may restrict logins must not be reachable unverified.

Evaluation (`ipAllowed`, `ip_restriction.go`): a matching `deny` blocks; if any `allow` rules exist the IP must match one; a deny-only policy allows non-matching IPs; no rules ⇒ open.

### Lifecycle status gate

`AuthEndpointTenantStatusMiddleware` (`middleware/tenant_status.go`) refuses end-user authentication for a tenant whose status isn't `active`, returning `403 tenant_unavailable`. It resolves the same tenants as the pre-auth IP gate (every `client_id`'s owner, including the `sub` of a `client_assertion`, plus the subdomain tenant), passes through identities that name no tenant, and **fails closed** on a resolver error. It deliberately doesn't distinguish suspended/inactive/unknown, to avoid disclosing tenant lifecycle state to anonymous callers.

A suspended or inactive regular tenant admits **no** sign-in, its own console and admins included (Keycloak realm `enabled=false`). Only root-tenant IT manages it, from the root tenant's console; the root tenant can never be suspended. The maintenance gate still leaves a tenant's console open. After sign-in the tenant is checked again on every request (MTN-003): `UserContextMiddleware` refuses a principal whose own tenant is not active (the status rides on the cached user context, which a status change invalidates), the service-facing PDP route and the gRPC interceptor refuse a token whose `tenant_id` names a non-active tenant, so session-less credentials (`client_credentials`, exchange, device, CIBA) stop working at once. Suspension also revokes the tenant's sessions and refresh tokens.

### Token binding (id ↔ uuid)

JWTs carry the opaque `tenant_uuid` in the `tenant_id` claim (never the internal PK — RFC 9068 least-disclosure). `shared.TenantRefResolver` (`internal/shared/tenant_ref.go`) maps uuid↔id: mint stamps the uuid, JWT-parse resolves it back to the internal id every scoping check expects. The mapping is immutable and cached.

## Implementation

### Ports

- **Internal API — port 8080** (`buildInternalRouter`, `internal/server/router.go`, VPN-only): tenant management (`/tenants…`), `/tenant-settings…`, `/ip-restriction-rules…`, plus the public tenant reads for the console.
- **Public API — port 8081** (`buildPublicRouter`, `router.go`, public internet): `TenantPublicRoute` (`GET /tenant`, `GET /tenant/{name}`) and the credential surface wrapped in the pre-auth IP/maintenance/status gates.

### Data model

| Table | Migration | Key columns / constraints |
|---|---|---|
| `tenants` | `001_create_tenants_table.go` | `tenant_id` PK; `tenant_uuid` UNIQUE; `name VARCHAR(63)` UNIQUE per-live (`uq_tenants_name … WHERE deleted_at IS NULL`); `status` default `active`; `is_system` with singleton index `uq_tenants_single_system … WHERE is_system = TRUE`; `metadata` JSONB; soft delete (`deleted_at`) |
| `tenant_members` | `050_create_tenant_members_table.go` | `role` CHECK `('owner','admin','member')`; FK → `tenants`/`users` `ON DELETE CASCADE`; `uq_tenant_members_tenant_user` (one membership per user/tenant); `uq_tenant_members_one_owner` (one live owner) |
| `tenant_settings` | `003_create_tenant_settings_table.go` | 1:1 with tenant (`idx_tenant_settings_tenant_id` UNIQUE); `rate_limit_config` / `audit_config` / `maintenance_config` JSONB with defaults; FK `ON DELETE CASCADE`; no soft delete |
| `ip_restriction_rules` | `055_create_ip_restriction_rules_table.go` | `type` CHECK `('allow','deny')`; `ip_address INET`; `status` CHECK `('active','inactive')`; FK → `tenants` `ON DELETE CASCADE`; soft delete |

Models: `internal/tenant/model_tenant.go`, `model_member.go`, `model_setting.go`, `internal/secpolicy/model_ip_restriction_rule.go`.

### Endpoints

Management (port 8080, JWT + permission middleware, `internal/tenant/routes.go`):

| Method / path | Permission | Notes |
|---|---|---|
| `GET /tenants` | `tenant:read` | Listing scoped: system-tenant members see all; others see only their own (`handler_tenant.go`) |
| `GET /tenants/{tenant_uuid}` | `tenant:read` | Non-system caller may only read own tenant |
| `POST /tenants` | `tenant:create` | System-tenant members only |
| `PUT /tenants/{tenant_uuid}` | `tenant:update` + **step-up** | Rename/status change: owner or system tenant only |
| `PUT /tenants/{tenant_uuid}/status` | `tenant:update` + **step-up** | Owner or system tenant; suspend/lift suspension: system tenant only |
| `DELETE /tenants/{tenant_uuid}` | `tenant:delete` + **step-up** | Body `{"confirm_name": "<slug>"}`. The tenant's owner, or root IT through the cross-tenant rule; system tenant undeletable |
| `GET /tenants/{tenant_uuid}/members` | `tenant:read` | |
| `POST /tenants/{tenant_uuid}/members` | `tenant:update` + **step-up** | Owner role reserved to system-tenant admins |
| `PATCH /tenants/{tenant_uuid}/members/{tenant_member_uuid}/role` | `tenant:update` + **step-up** | Owner (or root IT through the cross-tenant rule) only; `role=owner` is the ownership transfer (current owner) or a root-IT recovery with `reason` |
| `DELETE /tenants/{tenant_uuid}/members/{tenant_member_uuid}` | `tenant:update` + **step-up** | Owner cannot be removed directly |
| `GET/PUT /tenant-settings/{rate-limit\|audit\|maintenance}` | `tenant-setting:read` / `:update` | JSONB section per config type |
| `GET/POST /ip-restriction-rules`, `GET/PUT/DELETE /ip-restriction-rules/{uuid}`, `PATCH …/status` | `ip-restriction-rule:{read,create,update,delete}` | `internal/secpolicy/routes.go` |

Public (ports 8080 + 8081, no auth): `GET /tenant` (system tenant, or bootstrap with `?domain=`), `GET /tenant/{name}`.

gRPC `TenantService` (`internal/tenant/handler_tenant_grpc.go`): `GetDefaultTenant`, `ListTenants`, `GetTenant`, `CreateTenant`, `UpdateTenant`, `SetTenantStatus`, `SetTenantBillingStatus`, `DeleteTenant`, `ListTenantMembers`, `AddTenantMember`, `UpdateTenantMemberRole`, `RemoveTenantMember`. The acting user is taken from the **verified token**, never the request body (`grpcActorUserID`), and mutating RPCs fail closed for service principals that carry no user identity.

### Reserved slugs & validation

`validateTenantSlug` (`internal/tenant/validation_tenant.go`, enforced at the service layer so REST and gRPC are both covered): 3–63 chars, pattern `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, and rejects reserved names that would shadow a platform host: `system, console, api, control-api, control, auth, www, admin, root, rabbitmq, prometheus, grafana, signoz`.

## Configuration

| Env var | Purpose |
|---|---|
| `APP_FRONTEND_IDENTITY_HOSTNAME` | System-tenant base host for the identity (login) surface; regular tenants resolve as `{name}.{host}` |
| `APP_FRONTEND_CONSOLE_HOSTNAME` | System-tenant base host for the console (admin) surface |

Per-tenant settings live in `tenant_settings` (managed via `/tenant-settings/*`), with these default shapes (`internal/tenant/defaults_setting.go`):

- `rate_limit_config`: `{enabled:false, requests_per_window:100, window_duration_seconds:60, per_ip:true, exempt_ips:[], endpoint_overrides:{}}`
- `audit_config`: `{enabled:true, retention_days:90, pii_masking:true, log_level:"info", event_types:[]}`
- `maintenance_config`: `{enabled:false, message:"…maintenance…", scheduled_start:null, scheduled_end:null}`

Per-tenant `ip_restriction_rules` are managed via `/ip-restriction-rules`. Tenant `status` (`active`/`inactive`/`pending`/`suspended`, `internal/shared/constants.go`) and member `role` (`owner`/`admin`/`member`) are per-tenant record state, not env config.

## Security considerations

- **Strict record isolation.** `ValidateTenantAccess` (`service_tenant.go`) grants access only to the actor's own tenant(s). A system-tenant identity is deliberately **not** a cross-tenant read override — on REST that power is confined to tenant *management* through the cross-tenant rule (R2) and its per-tenant grants, so a compromised system-admin token cannot read every tenant's users/roles/clients/IdPs.
- **Host is authoritative for tenant binding.** Request tenant is derived server-side from the request host, never from a caller-supplied `tenant_id`/`client_id`; security-sensitive resolution trusts forwarded host headers only from trusted proxies (`ResolveRequestTenantTrusted`).
- **Reserved-slug enforcement is security-critical.** A tenant named `console`/`auth`/… would otherwise resolve to a platform host; slugs are validated at the service layer for both REST and gRPC.
- **Fail-closed pre-auth gates.** Pre-auth IP restriction and tenant-status gates fail **closed** (`503`/`403`) when a resolved tenant's rules/status can't be verified; the post-auth IP gate fails **open** to avoid ejecting live sessions on transient blips.
- **Step-up on privileged tenant writes.** Tenant update/status/delete and all member mutations require `RequireStepUp`, so a replayed `acr=1` session can't rename/suspend a tenant or hand itself tenant-wide super-admin.
- **No cross-tenant member sourcing.** A member is an account of its own tenant; the only copy is root IT adding a platform operator, which carries no password. Naming another tenant's user answers 404 (no existence oracle).
- **Least-disclosure token claims.** The `tenant_id` claim carries the opaque `tenant_uuid`, not the internal bigint PK (RFC 9068).
- **Root-IT actions are audited in both tenants (MTN-013).** A management audit row for a cross-tenant call is written to the target tenant, with `actor_tenant_id` naming the root so the target's audit list resolves the operator's name, and a twin row is written to the root tenant, whose retention the target cannot shorten. REST handlers, the REST backstop and the gRPC audit interceptor all follow the target the cross-tenant rule granted. `tenant.*` and `tenant_member.*` integration events are also emitted to the root tenant (the copy's payload carries `tenant_uuid`), and `tenant.deleted` is emitted before the cascade removes the tenant's webhook endpoints.
- **Deletion & retention respect audit immutability.** The retention purge sets transaction-local GUCs so the tenant-delete cascade can pass the append-only audit tables' immutability triggers, rather than weakening those triggers globally.

## Related

- `./authentication.md` — the credential surface these pre-auth tenant gates wrap
- `./security-settings.md` — password/registration/lockout/session config and IP-restriction rules
- `./setup-and-bootstrap.md` — first-run creation of the system tenant and per-tenant baseline seeding
- `./clients.md` — clients and federated connections advertised per surface in the bootstrap response
- `./registration-and-invites.md` — how users enter a tenant's shared user pool
