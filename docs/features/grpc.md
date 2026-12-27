# gRPC Control Plane

> An opt-in, mTLS-guarded gRPC surface on `:50051` that an orchestrator (maintainerd core) and peer services drive to provision IAM resources and run runtime decisions (authorization, introspection, user reads) against this auth instance.

| | |
|---|---|
| **Status** | Implemented. Listener is OPT-IN and OFF by default; the provisioning half is a further explicit opt-in. |
| **Code** | `internal/server` (server, interceptors, permission map, audit, health, TLS); `internal/setup` (bootstrap SetupService handler); `internal/platform/config` (gating); `internal/platform/apperror` (gRPC error mapping) |
| **Endpoints** | gRPC on `:50051` (`internal/shared/constants.go`). Package `maintainerd.auth.v1`. 14 app services + `grpc.health.v1.Health` + server reflection (non-prod). Not an HTTP route surface. |
| **Storage** | No gRPC-specific tables. Reuses the same repositories/tables as REST; mutating calls write `management_audit_log` from the service, with the audit interceptor as a backstop. Bootstrap single-use state is inferred from the system-tenant row (no ledger). |
| **Config** | `GRPC_ENABLED`, `CONTROL_PLANE_ENABLED`, `INSTANCE_ROLE`, `GRPC_TLS_CERT_FILE`, `GRPC_TLS_KEY_FILE`, `GRPC_CLIENT_CA_FILE`, `GRPC_REQUIRE_MTLS`, `SETUP_BOOTSTRAP_TOKEN` |

## Overview

gRPC here is **not** a second product API. It is the machine control plane and runtime data plane for service-to-service traffic. Browser and end-user flows (login, registration, password reset, MFA enrollment, consent) stay on REST and are intentionally absent from gRPC.

The surface splits into two roles gated by two independent switches (`internal/platform/config/control_plane.go`):

| Role | Switch | What it serves |
|---|---|---|
| **Runtime / data plane** | `GRPC_ENABLED=true` | Authorization PDP, token introspection, and the user/profile **reads** a peer service makes to run itself. Any multi-service deployment needs this; it does not expose provisioning. |
| **Control plane / provisioning** | `CONTROL_PLANE_ENABLED=true` | Everything above **plus** tenant/service/api/permission/policy/role/client and workload-identity provisioning, plus one-time bootstrap. Implies `GRPC_ENABLED` and **forces mTLS**. |

The two were split deliberately: gating a PDP behind "control plane" would force an organization to expose tenant/client/policy provisioning just to obtain an authorization check — "taking the dangerous surface to get the safe one" (`control_plane.go`).

Default deployment is **standalone**: both switches off → **no listener is bound at all** (`internal/server/grpc.go`). Not bound-and-firewalled, not bound-and-authenticated — not bound.

## How it works

### Startup and gating

1. `StartGRPCServer` (`grpc.go`) runs as a best-effort goroutine alongside REST (`cmd/server/workers.go`); REST owns process lifetime.
2. If `config.GRPCEnabled` is false, it logs once and returns without binding (`grpc.go`). `GRPCEnabled = ControlPlaneEnabled || GRPC_ENABLED` (`config.go`).
3. Otherwise it listens on `:50051`, builds server options (TLS + interceptor chains + 10 MiB max recv/send), registers services, sets health, and `Serve`s (`grpc.go`).
4. On `ctx` cancellation it flips overall health to `NOT_SERVING` and `GracefulStop`s to drain in-flight RPCs (`grpc.go`).

### Which services get registered

`grpcServices` (`grpc.go`) reads one authoritative list (`allGRPCServices`, `grpc.go`):

- **Control plane ON** → all 14 services registered.
- **Control plane OFF** → administrative services are **not registered at all** (`grpcAdministrativeServices`, `grpc.go`), so they never appear in reflection or the health surface. Only runtime services register: `AuthorizationService`, `OAuthIntrospectionService`, `UserService`, `UserProfileService`.

`UserService`/`UserProfileService` are **mixed**: their reads are runtime, their writes are administrative. Since gRPC registers whole services, their write methods are refused per-method instead of by withholding the service (`grpcAdministrativeMethods`, `grpc_permissions.go`; refusal at `grpc_interceptors.go`).

### Per-request auth pipeline

Unary interceptor chain (`grpc_interceptors.go`): **recovery → logging → timeout(60s) → auth → audit**. Stream chain is the same minus audit. `authenticateAndAuthorizeGRPC` runs, in order:

1. **Instance-role check** (`authorizeInstanceRole`) — core-provisioning RPCs are refused unless `CONTROL_PLANE_ENABLED` **and** `INSTANCE_ROLE=system`. Fails closed → `FailedPrecondition`. This is checked before any signature verification.
2. **Administrative-method-on-mixed-service** — a write on `UserService`/`UserProfileService` with the control plane off → `FailedPrecondition`.
3. **Bootstrap methods** — `SetupService` RPCs authenticate with the pre-shared `x-setup-token` metadata (`authorizeSetupBootstrap`), not a JWT, because at first boot no principals exist.
4. **Permission lookup** — `grpcServicePermissions` (`grpc_permissions.go`) is the entire authenticated surface. Any `maintainerd.auth.v1.*` method absent from it is **default-denied** (`PermissionDenied`); infrastructure services (health, reflection) fall outside the app prefix and pass through.
5. **Verified caller** (`grpcVerifiedCaller`) — requires `authorization: Bearer <jwt>`. Validated as an **access token only** (`jwt.ValidateAccessTokenWithContext`); an ID token is rejected. **DPoP sender-constrained tokens are refused** — a DPoP proof covers an HTTP method+URL and cannot be proven over gRPC.
6. **Certificate binding** (RFC 8705, `enforceGRPCCertBinding`) — if the client is registered with a bound cert thumbprint, the token must be presented over the connection holding that exact client certificate. This is gRPC's sender-constraint substitute for DPoP.
7. **Rate limit** — `GRPC_RATE_LIMIT_PER_MINUTE` calls a minute per principal (default 600), counted in Redis so every replica shares the budget; if Redis fails, each replica falls back to its own window. `PDP_RATE_LIMIT_PER_MINUTE` can give the decision point a budget of its own. Keyed `svc:`/`client:`/`sub:` (`grpcPrincipalKey`). Over → `ResourceExhausted`.
8. **Service-account check** — `svc` claim or `sub_type=service` required, else `PermissionDenied`.
9. **Step-up** — methods in `grpcStepUpMethods` require `acr` = level 2 (`jwt.ACRLevel2`), else `PermissionDenied`.
10. **PDP decision** — for PDP-gated methods (non-empty permission), calls `AuthorizationService.Authorize` with the caller's `svc` principal, the method's action, and the token's `TenantID`. A missing PDP fails closed (`Internal`); a token with no tenant is refused so the lookup cannot collapse onto the system tenant's service. The interceptor then installs a call authorizer (`grpcCallAuthorizer`, IAM-013) that handlers use to ask the PDP about the call's action on a concrete TARGET: a system-tenant principal reaches another tenant only where its policy allows the action on `mrn:auth:<tenant>::tenant/<uuid>` (one rule, `middleware.GRPCAssertCallerMayActOnTenant`, plus the tenant handler's management/read checks), and a service actor wiring a role must be allowed the action on `mrn:auth:<tenant>::permission/<name>` for each permission it attaches. A policy resource of `*` (the setup control policy) still allows every target; a policy scoped to `mrn:auth:acme::*` reaches tenant `acme` only.
11. **Auth context + actor** — builds `AuthContext` (`grpcAuthContext`). For state-changing RPCs that act for a user (`grpcActorRequiredMethods`), the acting user comes **only** from an RFC 8693 delegated token minted by token exchange (IAM-019): `act.sub` must equal the presenting `client_id` (else `Unauthenticated`), `sub` is the delegating user's UUID, who must live in the caller's own tenant (`user.ValidateTenantAccess`, no system override) and be active. The call is **bounded by the user**: the PDP decides for the actor service (`svc`), and the user must also hold the method's permission, else `PermissionDenied`. Step-up methods read the user's `acr`/`auth_time`, carried through the exchange. The custom `on_behalf_of` claim is no longer honoured.

### Health, reflection, correlation, telemetry

- **Health** — `grpc.health.v1.Health/Check` and `Watch`. Each served service is advertised `SERVING` at register; overall (`""`) reflects **readiness** — DB reachable, optional Redis reachable, JWKS public key loaded — refreshed every 5 s (`grpc.go`).
- **Reflection** — registered only when `AppEnv != "production"` (`grpc.go`).
- **Request correlation** — accepts `x-request-id` (aliases `request-id`, `x-correlation-id`, `correlation-id`), synthesizes a UUID if absent, logs it, and returns it in **trailing** metadata.
- **Telemetry** — OpenTelemetry via `otelgrpc.NewServerHandler()` stats handler (`grpc.go`).
- **Audit** — every **mutating** RPC leaves at least one `management_audit_log` row: the service's own row (with the calling principal under `caller`), or else the interceptor's floor row (who/what/outcome); reads are not audited (`grpc_audit_interceptor.go`).

## Implementation

### Served services (`maintainerd.auth.v1`)

`allGRPCServices` (`internal/server/grpc.go`). "System-only" = registered only with the control plane on **and** `INSTANCE_ROLE=system`.

| Service | Kind | Handler package |
|---|---|---|
| `AuthorizationService` (`Authorize`, `GetMyPolicyBundle`) | Runtime PDP | `iam` |
| `OAuthIntrospectionService` (`Introspect`) | Runtime | `oauth` |
| `UserService` | Mixed (reads runtime; writes control-plane) | `user` |
| `UserProfileService` | Mixed | `user` |
| `SetupService` | Bootstrap (system-only) | `setup` |
| `TenantService` | Control plane (system-only) | `tenant` |
| `TenantSettingService` | Control plane (system-only) | `tenant` |
| `ServiceService` | Control plane (system-only) | `iam` |
| `APIService` | Control plane (system-only) | `iam` |
| `PermissionService` | Control plane (system-only) | `iam` |
| `PolicyService` | Control plane (system-only) | `iam` |
| `RoleService` | Control plane (system-only) | `iam` |
| `ClientService` | Control plane (system-only) | `client` |
| `WorkloadIdentityFederationService` | Control plane (system-only) | `federation` |

A service fetches its own policy bundle with `AuthorizationService.GetMyPolicyBundle`, a runtime method served whenever gRPC is (IAM-031). `ServiceService.GetMyPolicyBundle` is its deprecated twin, kept one release and served only with the control plane.

`ServiceService.GetMyPolicyBundle` and `TenantService.GetDefaultTenant` are **peer-service** methods (`grpcPeerServiceMethods`, `grpc_permissions.go`): read-only, service-account-authenticated (permission `""`), and exempt from the system-instance restriction so ordinary instances can still call them.

> Everything else (auth events, branding, email and SMS config and templates, identity providers, invites, IP rules, registration flows, security settings, webhook endpoints) is **REST and console only**. The `.proto` files keep some of their messages but declare no service for them.

### Key files

| Concern | File |
|---|---|
| Listener, opt-in gate, registration, TLS, health | `internal/server/grpc.go` |
| Interceptor chain, auth/authz, cert binding, on-behalf-of, rate limiter, request-id | `internal/server/grpc_interceptors.go` |
| Permission map, step-up set, bootstrap set, administrative/system-only/peer sets | `internal/server/grpc_permissions.go` |
| Mutating-call audit interceptor | `internal/server/grpc_audit_interceptor.go` |
| Bootstrap SetupService gRPC handler | `internal/setup/handler_setup_grpc.go` |
| Two-switch + instance-role config, control-plane TLS validation | `internal/platform/config/control_plane.go`, `internal/platform/config/config.go` |
| `error → gRPC status` mapping (+ AIP-193 details) | `internal/platform/apperror/grpc.go` |
| Generated stubs | `api/gen/maintainerd/auth/v1/` (package `authv1`), the nested module `github.com/maintainerd/maintainerd-auth/api` that other repos import (ECO-040) |
| Proto sources | `proto/maintainerd/auth/v1/*.proto` |

### Permission gating

`grpcServicePermissions` (`grpc_permissions.go`) maps every served method → the permission the caller's service account must hold; `""` = authenticated-but-not-PDP-gated (verification-style reads like `Authorize`, `Introspect`, `GetMyPolicyBundle`, `GetDefaultTenant`). Workload-identity federation permissions are merged in via `init()`. Permission strings are identical to the REST internal API — one authorization vocabulary across both transports.

Step-up-required methods (`grpcStepUpMethods`): `SetTenantStatus`, `DeleteTenant`, `UpdateTenantMemberRole`, `UpdateAuditConfig`, `GetClientSecret`, `RotateClientSecret`, `SetUserStatus`, `DeleteUser`, `ForceUserPasswordChange`, `AssignUserRoles`, `RemoveUserRole`, and the IAM edits REST gates.

Step-up when a delegated user is behind the call (`grpcDelegatedStepUpMethods`, MTN-012): `CreateTenant`, `UpdateTenant`, `SetTenantBillingStatus` (IAM-033), `AddTenantMember`, `InviteTenantOwner`, `RemoveTenantMember`, `UpdateRateLimitConfig`, `UpdateMaintenanceConfig`. A bare service principal keeps the PDP-only path, so control-plane provisioning is unaffected. `TestGRPCStepUp_TenantWritesHaveAStepUpDecision` fails when a new mutating `TenantService`/`TenantSettingService` RPC has no step-up decision.

### Bootstrap (SetupService)

Bootstrap RPCs (`grpcBootstrapMethods`): the 9 `SetupService` methods, called in the order [core.md §3](../integration/core.md#3-bootstrap-once) documents (`CreateAdmin` last: it activates the system tenant and locks setup). They are gated by `SETUP_BOOTSTRAP_TOKEN` (constant-time compare, `authorizeSetupBootstrap`), and locked by the setup service (`ensureSetupOpen`) once the system tenant exists — single-use is a property of that row, not a separate ledger (`grpc_interceptors.go`). `RegisterControlService`, `EnsureControlClient`, `EnsureResourceAPI`, `EnsureRole`, `EnsureConsoleClient` are additionally **system-instance-only** (`grpcSystemInstanceOnlyMethods`). See [./setup-and-bootstrap.md](./setup-and-bootstrap.md).

### Error model

`apperror.ToGRPCError` / `classifyGRPCError` (`internal/platform/apperror/grpc.go`) map domain errors to canonical codes, attaching AIP-193 `ErrorInfo` and, where relevant, `BadRequest` (validation) or `RetryInfo` (throttling) details. Raw internal errors are never leaked.

| Situation | gRPC code |
|---|---|
| Missing/invalid/expired token; DPoP-bound token; wrong bound cert; bad setup token | `Unauthenticated` |
| Valid token, no policy/permission; not a service account; missing step-up; unmapped method; on-behalf-of guard | `PermissionDenied` |
| Control plane off / wrong instance role for the method | `FailedPrecondition` |
| Validation failure | `InvalidArgument` (+ `BadRequest`) |
| Not found / not in caller's tenant | `NotFound` |
| Uniqueness / state conflict | `AlreadyExists` |
| Rate limit exceeded | `ResourceExhausted` (+ `RetryInfo`) |
| Dependency down | `Unavailable` |
| Deadline hit | `DeadlineExceeded` |
| Panic / unhandled | `Internal` |
| The same `request_id` is still being served | `Aborted` |

### Idempotent creates (ECO-037)

`grpcIdempotencyUnaryInterceptor` (`grpc_idempotency.go`) runs after auth. A `Create*` request with a `request_id` (AIP-155) is keyed by the verified principal, the method and the id in Redis for 24 hours: a repeat returns the stored first response (secrets removed), a repeat with another body is `InvalidArgument`, and a failed create is forgotten. Without Redis a `request_id` is refused (`FailedPrecondition`). The contract is [core.md §8](../integration/core.md#8-idempotency).

## Configuration

All resolved in `internal/platform/config` at startup.

| Env var | Default | Effect |
|---|---|---|
| `GRPC_ENABLED` | `false` | Binds `:50051` and serves runtime services. Forced `true` when `CONTROL_PLANE_ENABLED=true` (`config.go`). |
| `CONTROL_PLANE_ENABLED` | `false` | Adds the provisioning surface; **implies `GRPC_ENABLED`** and **forces mTLS** (`config.go`). |
| `INSTANCE_ROLE` | `system` | `system` or `regular`. Only a `system` instance serves core-provisioning RPCs; unrecognized values fail startup (`control_plane.go`). Inert unless the control plane is on. |
| `GRPC_TLS_CERT_FILE` / `GRPC_TLS_KEY_FILE` | unset | Server TLS keypair. **Required** when the control plane is on or in production. |
| `GRPC_CLIENT_CA_FILE` | unset | CA that must have issued the client cert. **Required** whenever mTLS is required. An empty/unparsable pool is fatal (would reject every peer). |
| `GRPC_REQUIRE_MTLS` | `false` | Requires+verifies client certs on a **non-control-plane** listener. The control plane derives mTLS from `CONTROL_PLANE_ENABLED` regardless of this flag (`grpc.go`). |
| `GRPC_RATE_LIMIT_PER_MINUTE` / `PDP_RATE_LIMIT_PER_MINUTE` | `600` / `0` (shared budget) | Calls a minute per principal, and an optional separate budget for the decision point. |
| `GRPC_MAX_CONCURRENT_STREAMS` | `100` | Concurrent calls one connection may hold. |
| `SETUP_BOOTSTRAP_TOKEN` | unset | Pre-shared credential for gRPC `SetupService`. Empty → gRPC setup disabled (standalone instances bootstrap via the REST wizard, which then needs the token in `X-Setup-Token`, or a loopback peer in production). |

TLS resolution (`loadGRPCTLSConfig`, `grpc.go`): control plane never runs in the clear; production requires TLS; a non-production, non-control-plane listener without a keypair logs a warning and runs plaintext. `MinVersion` is TLS 1.2. The control-plane guard is re-asserted at server construction (`grpc.go`) even though `loadGRPCTLSConfig` already enforces it — the cost of a mistake is a control plane serving an unverified peer.

Fixed (not env-tunable): request timeout 60 s, max message size 10 MiB, health refresh 5 s.

## Security considerations

- **Off by default, opt-in in two stages.** No switch → no socket. The dangerous provisioning surface is a separate, explicit opt-in from the safe runtime surface.
- **mTLS proves the peer on the control plane.** A bearer token asserts "it is core"; a verified client certificate demonstrates it. mTLS is mandatory and non-disableable when the control plane is on; an unreadable/empty client CA is fatal, never a silent downgrade (`control_plane.go`).
- **Instance role is unforgeable config.** `INSTANCE_ROLE` is fixed at provision time — not in the DB, not carried on any request — so no RPC can promote an ordinary instance into the ecosystem's system IAM. Ordinary instances answer no orchestrator-provisioning RPCs.
- **Access tokens only; theft-resistant tokens are honored, not bypassed.** ID tokens are rejected. DPoP-bound tokens are refused over gRPC (their proof can't apply); certificate-bound tokens (RFC 8705) must be presented over the exact bound client cert, verified from `VerifiedChains` (not client-supplied `PeerCertificates`).
- **Default-deny surface.** Any `maintainerd.auth.v1` method not explicitly classified is denied. A missing PDP fails closed. A tenant-less service token cannot reach a PDP-gated method.
- **Delegation is RFC 8693, signed, tenant-bounded, user-bounded and revocation-aware.** The actor comes only from a token-exchange delegated token (`act` names the presenting client, `sub` the user), the user must belong to the caller's tenant (no system-tenant override) and be active, and the call never exceeds the user's own permissions. `GetMyPolicyBundle` and the REST PDP refuse delegated tokens (they cannot resolve the user); gRPC `Authorize` answers actor policy AND user permission.
- **Rate limiting precedes expensive work** and is checked before the cert-binding budget can be consumed by another principal.
- **Full audit of mutations.** The interceptor guarantees a who/what/outcome row for every mutating RPC whose service wrote none, so the control plane — the actor most worth auditing — is never invisible.

## Related

- [./setup-and-bootstrap.md](./setup-and-bootstrap.md) — the SetupService bootstrap sequence gRPC exposes.
- [./federation.md](./federation.md) — workload identity federation served over the control plane.
- [./multi-tenancy.md](./multi-tenancy.md) — tenant boundary the token/actor checks enforce.
- [./clients.md](./clients.md) — OAuth clients, secrets, and certificate binding administered here.
- [./authentication.md](./authentication.md) — access-token issuance and the claims the interceptor verifies.
