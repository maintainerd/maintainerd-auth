# ADR-0006: Standalone and ecosystem modes, the core control-plane contract, and system-service availability

- Status: accepted
- Date: 2026-12-06
- Tickets: IAM-013, ECO-005, ECO-006, ECO-007, ECO-008, ECO-023, ECO-031, TST-021, TEN-017, MTN-001; gaps filed by this ADR: ECO-036 to ECO-042, IAM-028 to IAM-032, PLT-034 to PLT-039, HYG-007, TST-029

## Context

maintainerd-auth ships as one binary with two uses:

1. **Standalone.** A complete, Cognito-like identity provider that an
   organisation drops into its own stack. Nothing else from maintainerd is
   present.
2. **Ecosystem system service.** The IAM of the maintainerd platform, the
   AWS IAM of the platform. Core (the orchestrator) provisions tenants, apps
   and machine identities through it, and every platform service asks it for
   authorization decisions. It must not go down. Core may set up, configure
   and control only a **small, named portion** of it, never the whole thing.

Core is not built yet. Its integration will be written against whatever auth
publishes, so auth publishes the contract first. The building blocks exist
today but are spread over flags, comments and tickets:

- A single switch, `CONTROL_PLANE_ENABLED`, already separates the two modes
  (`internal/platform/config/config.go:242`). It forces the gRPC listener
  (`config.go:246`) and mutual TLS (`config.go:259-266`), and boot fails
  without the TLS files (`internal/platform/config/control_plane.go:108-129`).
- The gRPC surface is default-deny. Every served method maps to one
  permission (`internal/server/grpc_permissions.go:27-134`), and an unmapped
  `maintainerd.auth.v1` method is refused (`internal/server/grpc_interceptors.go:257-265`).
- IAM-013's auth half asks the PDP about the concrete target MRN, not only the
  method (`grpc_interceptors.go:363`, `:373-390`).
- Core's control policy was `Resource: ["*"]` over a default action set that
  included every `tenant:*` action. IAM-028 scoped it to MRNs and denied
  destruction (`internal/setup/seeder/013_control_actions.go`).

The options were: (a) give core full management access, as a super-admin
token on the REST console API; (b) give core a dedicated, narrow gRPC surface
with its own machine credential and least-privilege policy; (c) put core's
needs into auth's database schema directly. Option (a) breaks the owner's "small
portion, never full access" rule and turns one compromised orchestrator into a
takeover of every tenant. Option (c) couples two release trains and bypasses
every guard. **We take (b)**, which is also how AWS Organizations, Keycloak's
admin client with fine-grained admin permissions, and Auth0's Management API
with scoped M2M tokens work.

## Decision

### 1. Two modes, chosen by configuration only

The mode is deployment configuration, fixed at boot, never a database row
and never anything a request can carry.

| Mode | How to run it | Surfaces |
|---|---|---|
| **Standalone** (default) | Set none of the core-only settings below | REST `:8080` (console), `:8081` (public), `:8082` (probes, metrics). No gRPC listener (`internal/server/grpc.go:70-78`). First-run setup through the REST wizard (`internal/setup/routes.go:24-39`) |
| Standalone, multi-service | `GRPC_ENABLED=true` (+ TLS files) | Adds the runtime gRPC services only: PDP, introspection, user and profile reads (`grpc.go:170-189`). No provisioning service is registered and administrative user writes are refused (`grpc_interceptors.go:242-246`) |
| **Ecosystem, system IAM** | `CONTROL_PLANE_ENABLED=true`, `INSTANCE_ROLE=system`, mTLS files, `SETUP_BOOTSTRAP_TOKEN` | Adds the control-plane gRPC services core drives (section 2). REST tenant lifecycle is refused with `tenant_managed_by_controller` (`internal/tenant/handler_tenant.go:618-630`, TEN-017) |
| Ecosystem, ordinary instance | `CONTROL_PLANE_ENABLED=true`, `INSTANCE_ROLE=regular` | Core bootstraps it through `SetupService`, then it is administered through its own console. The provisioning services answer `FailedPrecondition` (`grpc_interceptors.go:487-502`, `grpc_permissions.go:355-379`) |

**Auth starts with no core-related configuration at all.** Every core-only
setting defaults to the standalone value, and `validateControlPlaneTLS`
returns early when the control plane is off (`control_plane.go:109-111`).
With nothing set, no gRPC listener is bound and the server logs a standalone
deployment (`grpc.go:70-78`). The REST wizard accepts setup from loopback
only, unless `SETUP_BOOTSTRAP_TOKEN` is set and sent as `X-Setup-Token`
(`internal/setup/handler_setup.go:36-59`).

Every core-only setting and its default:

| Setting | Default | Read at | Effect |
|---|---|---|---|
| `CONTROL_PLANE_ENABLED` | `false` | `config.go:242` | The mode switch. Turns on gRPC and mTLS, registers the provisioning services, applies `SETUP_WINDOW_TTL`, refuses REST tenant lifecycle, and, with `RABBITMQ_URL` set, publishes every tenant's IAM change events to the broker (IAM-032, `internal/event/platform_feed.go`) |
| `GRPC_ENABLED` | `false` (forced `true` by the control plane) | `config.go:246` | Binds `:50051` (`internal/shared/constants.go:114`) |
| `GRPC_TLS_CERT_FILE`, `GRPC_TLS_KEY_FILE` | empty | `config.go:235-236` | Server certificate. Required with the control plane (`control_plane.go:112-113`) |
| `GRPC_CLIENT_CA_FILE` | empty | `config.go:237` | CA that issues core's client certificate. Required with the control plane (`control_plane.go:115-128`) |
| `GRPC_REQUIRE_MTLS` | `false` (forced `true` by the control plane) | `config.go:238`, `:265` | mTLS on a runtime-only listener |
| `INSTANCE_ROLE` | `system` | `config.go:267` | Only `system` serves provisioning RPCs. Unknown values fail boot (`control_plane.go:87-96`) |
| `SETUP_BOOTSTRAP_TOKEN` | empty | `config.go:280` | Single-use bootstrap credential. Empty disables gRPC setup (`grpc_interceptors.go:519-521`) |
| `SETUP_WINDOW_TTL` | `30m` | `config.go:247` | Closes orchestrated setup this long after start. Must be positive |

`INSTANCE_ROLE` stays `system` by default: the role only matters once the
control plane is on, and the party running several instances is the one that
marks its disposable ones `regular` (`control_plane.go:46-66`).

**Rule for contributors:** a new setting that only the ecosystem needs must
default to the standalone behaviour, must be listed in this table and in
`docs/contributing/environment-variables.md` (enforced by
`internal/platform/config/envdoc_test.go`), and must not change standalone
behaviour when unset.

### 2. The core control-plane contract

The contract core codes against is [`docs/integration/core.md`](../integration/core.md).
This section fixes its shape.

**Transport.** gRPC, package `maintainerd.auth.v1`, on `:50051` over mutual
TLS. The REST console API on `:8080` is **not** part of core's contract: it
only accepts tokens minted for the management console client
(`internal/server/router.go:74`) and is for humans. Core never reads auth's
database.

**Credentials.** There are three, each limited to one phase:

1. **Bootstrap (once).** The `x-setup-token` metadata carries
   `SETUP_BOOTSTRAP_TOKEN` (`grpc_interceptors.go:42-43`, `:518-554`). It opens
   only the `SetupService` methods (`grpc_permissions.go:247-257`). Single use
   comes from the system tenant leaving `pending`
   (`internal/setup/service_setup.go:674-694`) and from `SETUP_WINDOW_TTL`.
2. **Steady state: core's control client.** One dedicated `m2m` client,
   created by `EnsureControlClient`, bound to the control service that
   `RegisterControlService` created. It authenticates to the token endpoint
   with `private_key_jwt` (core keeps the private key; auth stores only the
   JWKS). The access token is requested **without** an audience, because the
   gRPC surface accepts only `aud == client_id` (`grpc_interceptors.go:624-633`).
   It carries `svc` and `sub_type=service` (`internal/oauth/service_token.go:657-706`)
   and is sent as `authorization: Bearer` on an mTLS connection. **The control
   client must be bound to core's client certificate** through
   `mtls_bound_cert_thumbprint` (enforced at `grpc_interceptors.go:295`).
   `EnsureControlClient` binds it to the verified certificate the bootstrap
   call arrived with, or to the one `bound_cert_thumbprint` names (ECO-039).
3. **Delegated human (rare).** For the few actions a human must own, core
   obtains an RFC 8693 token-exchange token whose `act.sub` is core's client
   (`grpc_interceptors.go:667-675`). The delegating user must hold the same
   permission (`grpc_interceptors.go:350-353`). Where step-up applies, the
   user's token must be `acr=2` and fresh (`grpc_interceptors.go:312-314`).

**Authorization.** Every call passes, in order:

1. the instance role (`grpc_interceptors.go:235-237`);
2. authentication, budgeted per peer (`:268-278`);
3. certificate binding (`:295`);
4. service-token check (`:299-301`);
5. caller's tenant active (`:305-307`);
6. per-principal rate limit (`:309-311`);
7. step-up (`:312-314`);
8. the PDP on the action (`:315-341`);
9. the PDP again on the concrete target MRN, inside the handler (IAM-013, `:363`).

Anything not granted by core's policy is denied. Resource names follow the
MRN grammar `mrn:auth:<tenant-slug>::<type>/<id>`
(`internal/platform/mrn/mrn.go:1-17`). Deny wins and there are no conditions
(`internal/iam/policy_evaluator.go:56-117`).

**Core's grant is the minimum per use case, not `*`.** The control policy
lists the actions below and names its resources as MRNs. Since IAM-028 it is
the default `RegisterControlService` writes (`seeder.DefaultControlPolicy`):
creation and read actions on `mrn:auth:*::tenant/*` and
`mrn:auth:<root-slug>::*`, with every `*:delete` and `client:secret:*`
denied. `allowed_actions` still grants its actions on `*`, for compatibility.

| Core use case | RPC (all `maintainerd.auth.v1`) | Permission (action) | Minimum resource | Credential |
|---|---|---|---|---|
| Bootstrap the system IAM | `SetupService.GetSetupStatus`, `CreateTenant`, `RegisterControlService`, `EnsureResourceAPI`, `EnsureControlClient`, `EnsureRole`, `EnsureConsoleClient`, `CreateAdmin` (last; it activates the tenant), `CompleteSetup` | none (bootstrap token) | — | Bootstrap |
| Create a customer tenant | `TenantService.CreateTenant` | `tenant:create` | `mrn:auth:*::tenant/*` | Control client (root-tenant principal only, `internal/tenant/handler_tenant_grpc.go:200-207`) |
| Read tenants | `TenantService.GetTenant`, `ListTenants` | `tenant:read` | `mrn:auth:<slug>::tenant/<uuid>` | Control client |
| Hand a tenant to its owner | `TenantService.InviteTenantOwner` | `tenant:owner:invite` | `mrn:auth:<slug>::tenant/<uuid>` | Control client (ECO-038); refused once the tenant has an owner |
| Tenant operational settings | `TenantSettingService.Get/UpdateRateLimitConfig`, `…MaintenanceConfig` | `tenant-setting:read`, `tenant-setting:update` | `mrn:auth:<slug>::tenant/<uuid>` | Control client |
| Suspend or reactivate a tenant for billing | `TenantService.SetTenantBillingStatus` (`suspended` or `active`, with a `reason`) | `tenant:status:billing` | `mrn:auth:*::tenant/*` | Control client, no step-up; audited with the reason (IAM-033) |
| Any other tenant status, delete a tenant; change members or the audit config | `SetTenantStatus`, `DeleteTenant`, `Add/Update/RemoveTenantMember`, `UpdateAuditConfig` | `tenant:update`, `tenant:delete`, `tenant-setting:update` | that tenant | **Delegated human with step-up** (`grpc_permissions.go:136-149`, `:182-191`, `:229-239`) |
| Register a first-party app's API and permissions | `ServiceService.CreateService`, `APIService.CreateAPI` (with `identifier`), `PermissionService.CreatePermission` | `service:create`, `api:create`, `permission:create` | `mrn:auth:<slug>::*` of the tenant that owns the app | Control client |
| Give the app's backend its machine policy | `PolicyService.CreatePolicy`, `ServiceService.AssignServicePolicy` | `policy:create`, `service:policy:assign` | `mrn:auth:<slug>::policy/*`, `::service/<name>` | Control client |
| Provision a service client | `ClientService.CreateClient` (`client_type=m2m`, `service_id`, config `token_endpoint_auth_method=private_key_jwt`, `jwks` or `jwks_uri`, `mtls_bound_cert_thumbprint`), `AddClientAPIs`, `AddClientAPIPermissions` | `client:create`, `client:api:create`, `client:api:permission:create` | `mrn:auth:<slug>::client/*` | Control client |
| Keyless workload identity | `WorkloadIdentityFederationService.CreateWorkloadIdentityFederation` | `workload-identity-federation:create` | `mrn:auth:<slug>::client/<uuid>` | Control client |
| Wire an app's roles | `RoleService.CreateRole`, `UpdateRole`, `AddRolePermissions` | `role:create`, `role:update`, `role:permission:create` | `mrn:auth:<slug>::permission/<app-prefix>:*` (the permission boundary, IAM-013) | Control client |
| Change or retire what core provisioned | `UpdateService`, `UpdateAPI`, `UpdatePermission`, `UpdatePolicy`, their `Set*Status`, `UpdateClient`, `UpdateWorkloadIdentityFederation`; `Delete*`, `RemoveServicePolicy` | the matching `:update` (default grant); `:delete`, `service:policy:remove` (owner grants explicitly) | `mrn:auth:<root-slug>::*`; `is_system` records refused | Control client, no step-up (ECO-036). A delegated token still steps up |
| Check a permission (PDP) | `AuthorizationService.Authorize` | none for itself; `policy:decision:query` to ask about another principal | `mrn:auth:<slug>::service/<name>` or `::user/<uuid>` | Control client or any service client |
| Fetch its own policy bundle | `AuthorizationService.GetMyPolicyBundle` (`ServiceService.GetMyPolicyBundle` is its deprecated, control-plane-only twin, IAM-031) | none | — | Any service client |
| Introspect a token | `OAuthIntrospectionService.Introspect` | none | — | Any service client |

**Denied by default and never in core's grant:** `user:*` and
`account:*:self` (all end-user data), `security-setting:*`,
`ip-restriction-rule:*`, `audit:read`, `auth_event:*`, identity providers,
branding, templates, email and SMS config, webhooks and signing keys
(`seeder/013_control_actions.go`). Most of these have no gRPC method at
all (`grpc_permissions.go:20-26`). Tenant destruction, membership and the
audit trail need a delegated human (above). An orchestrator that needs more
must ask for it by name, with its resource, in
`RegisterControlService.statements`, where the grant is visible.

**Contract rules.**

- **Versioning:** one proto package, `v1`. Changes are additive only, enforced
  by `buf breaking` against `main` (`Makefile:27-31`, `.github/workflows/ci.yml:16-39`).
  A breaking change ships as `v2` beside `v1`, and `v1` stays served for at
  least one minor release after `v2` is announced in `CHANGELOG.md`.
- **Errors:** canonical gRPC codes with an `ErrorInfo` (domain
  `maintainerd.auth`), plus `BadRequest` or `RetryInfo` details
  (`internal/platform/apperror/grpc.go:15-72`).
- **Idempotency:** every provisioning call is safe to retry. During setup the
  `Ensure*` RPCs are get-or-create and report `already_existed`. After setup,
  `Create*` takes an optional AIP-155 `request_id`: a repeat by the same
  principal within 24 hours returns the first response and creates nothing
  (ECO-037). Without one, `Create*` answers `AlreadyExists`, and `CreateAPI`
  names the existing API to a caller that may read it.
- **Retries:** retry only `Unavailable`, `ResourceExhausted` (after
  `RetryInfo`), `Aborted` (a `request_id` still in flight), and
  `DeadlineExceeded` on reads. Never retry
  `PermissionDenied`, `Unauthenticated` or `InvalidArgument`.

### 3. System-service availability requirements

In ecosystem mode auth is on every request path of the platform. These are
requirements. Each line names what the code does today, and the ticket for
what is missing.

| Requirement | Decision | Today |
|---|---|---|
| Liveness | `/livez` answers without touching dependencies | Met: `internal/server/health.go:51-56`, on `:8080` and `:8082` (`router.go:57`, `:178`) |
| Readiness | `/readyz` and gRPC `grpc.health.v1` reflect DB, Redis and signing keys, each probe bounded by its own short timeout, and flip to not-serving **before** any listener drains | Partly met: `health.go:60-117`, `grpc.go:92-101`, `:282-297`. No probe timeout and gRPC flips only after HTTP drained (PLT-036) |
| Stateless horizontal scaling | Any replica serves any request. Shared state lives in Postgres or Redis. Singleton jobs take a lock | Mostly met: sessions, DPoP nonces, replay caches and REST limits are shared. The gRPC limiter counts in Redis and falls back to a per-replica window only while Redis fails (`grpc_interceptors.go`, `grpcLimiter`, IAM-030). Retention and partition jobs run on every replica unlocked (`cmd/server/workers.go:58-87`, PLT-035) |
| Graceful shutdown | SIGTERM: readiness 503, wait `SHUTDOWN_DELAY_SECONDS`, drain HTTP and gRPC, then workers, then close stores | Met: `internal/server/rest.go:120-140`, `grpc.go:110-129`, `workers.go:100-108`. Set `SHUTDOWN_DELAY_SECONDS` above the load balancer's deregistration delay in ecosystem mode |
| Postgres failure | Boot retries, then exits. At runtime readiness goes false and requests fail fast. No data path pretends to succeed | Met: `internal/platform/config/db.go:47-53`, `health.go:70-77` |
| Redis failure | Abuse throttles may fail open. Security checks fail closed. **Token validation must keep working from the authoritative store.** A cold Redis must not resurrect revoked tokens | Not met: the JTI check fails every bearer validation when Redis errors (`cmd/server/bootstrap.go:111-116`, `internal/platform/jwt/jwt.go:1367-1374`), and the runbook calls this acceptable (`docs/operations/operator-runbook.md:164-168`) (PLT-034) |
| Key rotation without downtime | Publish the new key, keep old keys in JWKS until every token they signed has expired, and sign with the new key | Met for manual rotation: DB-backed keys synced every minute (`workers.go:89-92`), JWKS publishes every active key (`internal/oauth/handler_discovery.go:162-196`). Rotation is manual and REST-only (PLT-039) |
| Backup and restore | Postgres is the only state that must be backed up. Point-in-time recovery, with a tested restore drill | Runbook text only (`operator-runbook.md:228-234`). No drill (`docs/operations/soc-compliance.md:133-137`) (PLT-038) |
| Upgrade with zero downtime | Migrations are expand/contract: version N+1 runs on schema N, and contraction ships one release later. Migrations run as a separate step before the rollout | Not met: migrations run at boot on every replica (`bootstrap.go:83-87`) and there is no migrate command (`cmd/server/main.go:12`) or expand/contract rule (PLT-037). The create-only window until v0.2.0 stays (`docs/contributing/database-migrations.md:3-38`) |
| Rate limits so core cannot overload auth | Per-principal limits shared across replicas and configurable. A concurrency cap and keepalive policy on gRPC. A limit on the REST PDP | Met (IAM-030): `GRPC_RATE_LIMIT_PER_MINUTE` and an optional `PDP_RATE_LIMIT_PER_MINUTE`, per tenant and principal, counted in Redis (`grpc_interceptors.go`, `grpcLimiter`). `GRPC_MAX_CONCURRENT_STREAMS` and a keepalive policy (`grpc.go`, `grpcConnectionLimits`). The REST PDP shares the decision budget (`router.go`, `PDPRateLimitMiddleware`) |

### 4. How apps register

All apps are ordinary OAuth clients and resource servers. No app gets a
flag, a back door or a schema of its own.

- **First-party platform services** (maintainerd-secrets, maintainerd-storage,
  the backend of maintainerd-drive) are registered in the **root tenant** by
  core:
  - a `Service` named after the product;
  - an `API` whose `identifier` is the product's `AUTH_AUDIENCE`, an absolute
    `https://` URI that is unique across tenants (MTN-002);
  - its permissions, prefixed with the product name (`secret:read`);
  - a service-bound `m2m` client using `private_key_jwt` and bound to the
    workload's certificate, or a workload identity federation instead of a key;
  - a service policy for the calls the backend itself makes.

  The backend verifies tokens locally with the SDK (`iss`, `aud`,
  `tenant_id`) and calls the PDP for decisions that need policy.
- **First-party consoles** (the core console, a secrets console) are `spa`
  clients in the root tenant. They are first-party by registrable domain
  ([ADR-0001](0001-first-party-clients-by-registrable-domain.md)), not by a
  flag.
- **End-user-facing first-party apps** (maintainerd-drive) keep their end
  users in a **dedicated regular tenant**, never in the root tenant. The root
  tenant holds platform IT only (MTN-001, MTN-010). Drive's API identifier
  stays globally unique, so its tokens cannot be confused with another
  tenant's.
- **Developer apps** live in the developer's own regular tenant. The developer
  registers them through the console or REST. Core may do it on their behalf
  only with a grant scoped to that tenant (`mrn:auth:<slug>::*`), never
  through the root tenant's reach.

## Consequences

- Standalone stays the default and needs nothing from maintainerd. A
  contributor who makes a core-only setting mandatory, or makes standalone
  behaviour depend on one, breaks this ADR.
- Core gets a short, reviewable list of RPCs and permissions. Adding an RPC to
  the control plane means adding a row to `grpc_permissions.go`, which keeps it
  default-deny. It also means a row in the table above and in
  `docs/integration/core.md`, and a test in the contract suite (TST-029).
- Human-owned actions (tenant destruction, members, audit) cannot be
  automated by core alone. That is deliberate. The one exception, decided by
  the owner on 2026-12-06, is suspension and reactivation for billing, through a
  narrow audited action (IAM-033). The four owner decisions are recorded in
  `docs/integration/core.md`, "Owner decisions".
- The availability table is a release gate for ecosystem mode: ecosystem
  mode is not production-ready until PLT-034 and IAM-030 are done.
- Do not undo without a new ADR: core's access over the REST console API;
  any grant to core of `user:*`, the security settings or the audit trail; or a
  mode stored in the database.
