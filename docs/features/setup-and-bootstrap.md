# Setup & Bootstrap

> First-run provisioning of a maintainerd-auth instance — the system tenant, super-admin, and (for orchestrated installs) the control-plane principals — via either the REST setup wizard (gated by the bootstrap token, or loopback-only in production) or a token-gated gRPC `SetupService`.

| | |
|---|---|
| **Status** | Implemented |
| **Code** | `internal/setup` (service, REST + gRPC handlers, validation, bootstrap gating), `internal/setup/seeder` (baseline seed), `internal/server` (gRPC bootstrap auth, route mount) |
| **Endpoints** | REST (internal port `:8080`): `GET/POST /api/v1/setup/*`. gRPC (`:50051`): `maintainerd.auth.v1.SetupService` (9 RPCs, [core.md §3](../integration/core.md#3-bootstrap-once)) |
| **Storage** | No dedicated setup table — completion is derived from `tenants` (system tenant `status`), `users` (super-admin), `profiles`, plus the IAM/client rows written by the seeder and the `Ensure*` RPCs. All migrations are create-only (`internal/platform/runner/migration.go`). |
| **Config** | `SETUP_BOOTSTRAP_TOKEN`, `SETUP_WINDOW_TTL` (default `30m`), `CONTROL_PLANE_ENABLED`, `APP_ENV` |

## Overview

A fresh instance has no tenant, no users, and no service principals, so the first-run provisioning surface cannot authenticate with the normal JWT/PDP path. Setup exists to close that gap once, then lock itself.

There are **two mutually-exclusive bootstrap paths**, selected by whether the instance is orchestrated:

| Path | Who runs it | Transport | Gate |
|------|-------------|-----------|------|
| **REST setup wizard** | A human operator on a standalone / self-hosted install | Internal REST API on `:8080`, `/api/v1/setup/*` | `X-Setup-Token` when `SETUP_BOOTSTRAP_TOKEN` is set; otherwise loopback-only in production. Closes the moment the system tenant is `active` |
| **gRPC `SetupService`** | An orchestrator (core, via maintainerd-docker) | gRPC on `:50051` | Pre-shared `SETUP_BOOTSTRAP_TOKEN` + mTLS, plus a time-bounded window |

The distinguishing fact is `CONTROL_PLANE_ENABLED` (`bootstrapControlPlaneEnabled`, `internal/setup/bootstrap_config.go`): control-plane ON ⇒ orchestrated (gRPC listener up, mTLS forced). Both paths converge on the same `setup.SetupService` layer, so the two transports cannot disagree about what provisioning means.

## How it works

### Common gate — `ensureSetupOpen`

Every mutating setup call passes through `ensureSetupOpen` (`internal/setup/service_setup.go`). It closes on two independent, one-way conditions:

1. **Setup finished.** An **active** system tenant is the durable, replica-shared record that this instance has been bootstrapped (`service_setup.go`). There is no separate "setup closed" flag — the single-system-tenant constraint settles the race when two replicas hit a fresh instance together, and a second boolean could only drift.
2. **Window expired** (orchestrated only). See `ensureSetupWindowOpen` (`service_setup.go`): if `CONTROL_PLANE_ENABLED` and `time.Since(setupProcessStart) > SETUP_WINDOW_TTL`, the call fails closed with 403. `setupProcessStart` is anchored at **process start** (`service_setup.go`), not first request, so an attacker who reaches the instance first cannot restart the clock. The **standalone REST wizard is exempt** from the TTL (an interrupted operator must not find a silently self-locked instance).

### Path A — REST setup wizard (standalone)

Routes are mounted on the **internal** router (`internal/server/router.go`, `buildInternalRouter` → `:8080`) under `/api/v1/setup`, with stricter middleware than the global API: 1 MB request cap, a 30 s timeout, and a per-client rate limit (10/min per route) on the mutations (`internal/setup/routes.go`).

**Who may run it (`guardSetupMutation`, `internal/setup/handler_setup.go`).** Keycloak's bootstrap-admin model: setup works from the host itself, or from anywhere with the bootstrap credential.

| Instance | Mutations accepted from |
|---|---|
| `CONTROL_PLANE_ENABLED=true` and `SETUP_BOOTSTRAP_TOKEN` set | Nowhere: 403, bootstrap through gRPC |
| `SETUP_BOOTSTRAP_TOKEN` set | Any client that sends the token in the `X-Setup-Token` header (constant-time compare); otherwise 401 |
| No token, `APP_ENV=production` (or unset) | Only a direct loopback peer (`127.0.0.1`, `::1`); otherwise 403 telling the operator to set the token or run setup from the host |
| No token, `APP_ENV=development` | Anyone (local development) |

The loopback check reads the TCP peer (`r.RemoteAddr`), never `X-Forwarded-For`, and treats any forwarding header (`Forwarded`, `X-Forwarded-For`, `X-Real-IP`, `CF-Connecting-IP`) as remote: a reverse proxy on the same host connects from loopback on behalf of the whole internet. Behind a proxy, set `SETUP_BOOTSTRAP_TOKEN`.

The console wizard reads `setup_token_required` from `/setup/status` and, when it is true, shows a **Setup token** field and sends the value in `X-Setup-Token` (kept in memory for the wizard run, never stored).

1. `GET /api/v1/setup/status` — always available, never gated; returns `is_tenant_setup`, `is_admin_setup`, `is_profile_setup`, `is_setup_complete`, `controlled`, and `setup_token_required` (a boolean, never the token) (`GetSetupStatus`, `service_setup.go`). `is_setup_complete` is computed as `system tenant.Status == "active"` (`service_setup.go`).
2. `POST /api/v1/setup/create_tenant` — one-time. Creates the system tenant (`IsSystem=true`, `Status="pending"`), then in the same transaction runs the full baseline seeder for it (`setupRunSeeders(tx, "v0.1.0")`, `service_setup.go`). Refuses if any tenant already exists (`service_setup.go`). The tenant name must be a DNS-safe slug (`validation_setup.go`).
3. `POST /api/v1/setup/create_admin` — one-time, requires the tenant. Creates the super-admin user + identity, assigns the seeded `registered` and `super-admin` roles, adds a `tenant_members` `owner` row, and **flips the system tenant `Status` → `active`** (`service_setup.go`). The password is validated against the shipped default policy (`service_setup.go`). Because this call activates the tenant, setup is effectively complete once the admin exists.
4. `POST /api/v1/setup/create_profile` — **optional**, idempotent (`CreateProfile`, `service_setup.go`). The admin's profile is normally collected on first sign-in through the identity app; this endpoint only exists for an unattended bootstrap that wants to seed it early.
5. `POST /api/v1/setup/complete` — explicit lock (`CompleteSetup`, `service_setup.go`). Idempotent; requires `IsTenantSetup && IsAdminSetup` (**not** profile — see the drift note below) and ensures the system tenant is `active`.

**Orchestrated instances refuse the REST wizard.** Every wizard endpoint except `status` calls `guardSetupMutation` (`internal/setup/handler_setup.go`): if `CONTROL_PLANE_ENABLED` **and** a bootstrap credential is configured, it returns 403 and directs the caller to the gRPC surface. Both conditions are required — with the control plane off there is no gRPC listener, so closing REST too would leave an instance unable to bootstrap at all.

### Path B — gRPC `SetupService` (orchestrated)

The 9 bootstrap RPCs are the `SetupService` methods in `grpcBootstrapMethods` (`internal/server/grpc_permissions.go`). There is no gRPC `CreateProfile`: the admin's profile comes from the identity app on first sign-in, or the REST `create_profile` above. They bypass the JWT/PDP path (no principals exist yet) and are gated by `authorizeSetupBootstrap` (`internal/server/grpc_interceptors.go`):

1. If `SETUP_BOOTSTRAP_TOKEN` is empty → `PermissionDenied` "gRPC setup is disabled".
2. Read the token from the `x-setup-token` metadata header (`grpcSetupTokenKey`).
3. Rate-limit (`setup-bootstrap` bucket) before the credential is examined, so guessing is throttled.
4. **Constant-time compare** against `config.SetupBootstrapToken`. There is **no separate "already spent" ledger** — single-use is enforced entirely by `ensureSetupOpen` refusing every mutating call once the system tenant is active, plus the window TTL. When the control plane is on, R2 makes mTLS mandatory, so the caller has already presented a client cert signed by this deployment's CA before reaching here.

**The call order is core's contract** and lives in one place: [`docs/integration/core.md` §3](../integration/core.md#3-bootstrap-once), pinned by `TestCoreContract_BootstrapOrderIsDocumented` and run by `TestSetupService_ContractOverGRPC` and `TestCoreContract_UseCases`. In short: `CreateTenant`, then `RegisterControlService` and the `Ensure*` calls (each get-or-create, so a re-run is replay-safe), then `CreateAdmin` **last**, then `CompleteSetup`. `CreateAdmin` activates the system tenant, which locks setup, so any `Ensure*` sent after it is refused.

### Seeding

`create_tenant` runs `runner.RunSeeders` → `seeder.RunAll` (`internal/setup/seeder/run.go`), which seeds the global integration event-type catalog once, then calls `SeedTenant` for the system tenant. `SeedTenant` (`internal/setup/seeder/seed_tenant.go`) is the single source of truth for a tenant's baseline and is reused verbatim by admin-side tenant creation: it seeds the tenant-scoped `auth` service, API + permissions, identity provider, clients (`auth-console`, `auth-identity`) + URIs, `registered` + `super-admin` roles, role-permission grants, registration flows, email/SMS templates, security settings, and branding. The orchestrator control policy is **not** seeded (see below).

## Implementation

| Concern | Location |
|---------|----------|
| Service interface + impl | `internal/setup/service_setup.go` (`SetupService`), `service_setup.go` (`setupService`) |
| Orchestrator `Ensure*` RPCs | `internal/setup/service_setup_provision.go` |
| REST handlers + `guardSetupMutation` | `internal/setup/handler_setup.go` |
| gRPC handlers | `internal/setup/handler_setup_grpc.go` |
| Route mount (internal `:8080`) | `internal/server/router.go`; `internal/setup/routes.go` |
| gRPC registration | `internal/server/grpc.go` (`RegisterSetupServiceServer`) |
| gRPC bootstrap auth | `internal/server/grpc_interceptors.go`; method set `grpc_permissions.go` |
| DTO validation | `internal/setup/validation_setup.go` |
| Bootstrap mode flags | `internal/setup/bootstrap_config.go` |
| Baseline seed | `internal/setup/seeder/seed_tenant.go`, `seeder/run.go` |
| Control-plane deps wiring | `internal/app/services.go` (`ControlRegistrationDeps`) |

**Dependency split.** The REST wizard needs only the core repos; the `Ensure*`/`RegisterControlService` RPCs need extra IAM/client repos, grouped in `ControlRegistrationDeps` (`service_setup.go:65`) and passed as a variadic option (`service_setup.go:85`). `requireProvisioningDeps` (`service_setup_provision.go:665`) fails closed if a provisioning RPC is called without them wired.

<a name="control-policy"></a>**Control policy (built, not seeded).** `RegisterControlService` constructs the orchestrator's control policy in the same request that registers the principal receiving it (`ensureControlPolicy`, `controlPolicyDocument` in `service_setup_provision.go`). An existing policy is returned **unchanged**, never widened — so re-running registration cannot escalate an already-registered principal. The document comes from, in order: the request's `statements` (validated like any policy; every allow resource must be an `mrn:auth:` pattern, and auth adds the gRPC method surface `/maintainerd.auth.v1.*` the interceptor checks first); the legacy `allowed_actions`, granted on `*` (a bare `*` / `*:*` is stripped by `normalizeControlActions`); or, with neither, `seeder.DefaultControlPolicy(<root slug>)` (`internal/setup/seeder/013_control_actions.go`, IAM-028): creation and read actions on `mrn:auth:*::tenant/*` and `mrn:auth:<root-slug>::*`, and an explicit deny of `*:delete` and `client:secret:*`. Never granted by default: `user:*`, `account:*:self`, `security-setting:*`, `ip-restriction-rule:*`, `audit:read`, `auth_event:*`, `tenant:update`.

### Drift note — `CompleteSetup` and profile

`internal/setup/routes.go` comments that `create_profile` is "required before `/setup/complete`, which gates on `IsProfileSetup`." **The service does not gate on profile.** `CompleteSetup` requires only `IsTenantSetup && IsAdminSetup` (`service_setup.go`) and the comment there explains why: gating the lock on the profile once left setup unable to finish, because the tenant stayed `pending` and the tenant-status middleware then refused the very login that would have created the profile. Treat the profile as optional; the route comment is stale.

## Configuration

| Env var | Config field | Effect |
|---------|--------------|--------|
| `CONTROL_PLANE_ENABLED` | `config.ControlPlaneEnabled` (`config.go`) | `true` ⇒ orchestrated: enables the gRPC listener, forces gRPC mTLS, applies the setup-window TTL, and closes the REST wizard once a credential is set. |
| `APP_ENV` | `config.AppEnv` | Anything but `development` restricts a token-less REST wizard to loopback peers. |
| `SETUP_BOOTSTRAP_TOKEN` | `config.SetupBootstrapToken` (`config.go`) | Per-instance pre-shared credential. Gates the gRPC `SetupService` and, on a standalone instance, every REST wizard mutation (`X-Setup-Token`). **Empty disables gRPC setup entirely** and limits the REST wizard to loopback in production. Use at least 32 random bytes. Never logged. |
| `SETUP_WINDOW_TTL` | `config.SetupWindowTTL` (`config.go`) | Bounds how long the orchestrated setup surface stays reachable after process start. Default `30m`; must be `> 0`. Ignored for the standalone REST wizard. |

**Per-tenant / request settings.** The system tenant's identity is supplied at `create_tenant`: `name` (DNS slug, 3–63 chars), `display_name`, optional `description` (≤200 chars), and optional `metadata` (logo/favicon/language/timezone/date+time format/privacy+ToS URLs) — see `internal/setup/types.go` and `validation_setup.go`. The admin (`create_admin`) takes `username`, `email`, `password` (8–100 chars, plus the default policy check), optional `fullname`.

## Security considerations

- **First-admin password is policy-checked.** The bootstrap super-admin — the highest-privilege account, created on an unauthenticated route — is validated against `secpolicy.DefaultPasswordPolicy()` (`service_setup.go`). This closed a prior gap where the one creation path that skipped the blocklist/breach/strength checks accepted weak passwords like `password`.
- **DNS-slug tenant name.** `create_tenant` enforces the same slug pattern the tenant package uses elsewhere (`validation_setup.go`), preventing a bootstrap-time name (e.g. "My Company") that the console could then never re-save.
- **No first-visitor takeover.** `guardSetupMutation` (`handler_setup.go`) shuts the REST wizard on an orchestrated instance, demands `X-Setup-Token` when a credential is issued, and otherwise accepts only a direct loopback peer in production, so the "whoever arrives first creates the admin" race does not exist on a public instance.
- **Single-use without a ledger.** Bootstrap idempotence/single-use derives from the active system tenant + the window TTL, not a spent-token table — avoiding a second copy of that fact that could drift from it.
- **Orchestrator credentials avoid stored secrets.** `EnsureControlClient` uses `private_key_jwt` (RFC 7523) and stores no secret, so a DB dump yields nothing that can impersonate the orchestrator (`service_setup_provision.go`). `EnsureConsoleClient` is a public SPA client using `authorization_code` + PKCE S256 with no secret (`service_setup_provision.go`). Redirect / post-logout URIs must be absolute `https` (loopback `http` excepted) and may not contain wildcards (`validateHTTPSURIs`, `service_setup_provision.go`); a `jwks_uri` must be `https` (`service_setup_provision.go`).
- **Certificate-bound control client (ECO-039).** `EnsureControlClient` binds the client to the verified certificate the bootstrap call presented (`controlClientCertBinding`), or to the one `bound_cert_thumbprint` names, so a leaked control token is useless on any other connection. A re-run never moves an existing binding.
- **Least-privilege control policy.** The default control grant covers only the provisioning surfaces and withholds end-user mutation, the defences, and the audit trail (`013_control_actions.go`).
- **gRPC mTLS.** When the control plane is on, mTLS is mandatory (`GRPCRequireMTLS` forced true, `config.go`), so a bootstrap caller has proven a CA-signed client certificate before the token is even compared.

## Related

- `./grpc.md` — gRPC surface overview (the `SetupService` bootstrap-gated row and control-plane split).
- `./iam-authorization.md` — how the control policy / principals provisioned here are enforced at runtime.
- `./multi-tenancy.md` — the system tenant and per-tenant seeding baseline reused by `SeedTenant`.
- `./iam-authorization.md` — services, APIs, permissions, roles, and policies created during setup.
