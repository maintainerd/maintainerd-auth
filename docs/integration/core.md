# Integrating maintainerd core (the control plane)

This is the contract **maintainerd core** codes against when it drives
maintainerd-auth as the platform's IAM. The decision behind it is
[ADR-0006](../adr/0006-standalone-and-ecosystem-modes.md). Anything not listed
here is not part of the contract and is denied to core.

Core is not built yet. Items marked **(gap)** are missing on the auth side
today. Each names its ticket, and core must code around it as described until
the ticket is done.

| You need | Section |
|---|---|
| What to deploy and how to connect | [1](#1-run-auth-in-ecosystem-mode), [2](#2-connect) |
| The one-time bootstrap | [3](#3-bootstrap-once) |
| Core's steady-state credential | [4](#4-the-control-credential) |
| Which RPC for which job | [5](#5-operations-by-use-case) |
| Authorization checks (PDP) | [6](#6-authorization-decisions-pdp) |
| Errors, idempotency, retries, limits, versioning | [7](#7-errors) to [10](#10-versioning) |
| SDK coverage | [11](#11-sdks) |
| Every method, by credential | [12](#12-the-contract-method-by-method) |

## 1. Run auth in ecosystem mode

Core provisions the system IAM with these settings. Everything else keeps its
standalone default.

| Setting | Value core sets |
|---|---|
| `CONTROL_PLANE_ENABLED` | `true` |
| `INSTANCE_ROLE` | `system` for the platform IAM, `regular` for a developer's disposable instance |
| `GRPC_TLS_CERT_FILE`, `GRPC_TLS_KEY_FILE` | auth's gRPC server certificate |
| `GRPC_CLIENT_CA_FILE` | the CA that issues core's client certificate. Boot fails without it |
| `SETUP_BOOTSTRAP_TOKEN` | a random secret of 32 bytes or more, unique per instance, from the secret provider |
| `SETUP_WINDOW_TTL` | optional; `30m` by default. Bootstrap must finish inside it |
| `SHUTDOWN_DELAY_SECONDS` | above the load balancer's deregistration delay, for example `15` |
| `RABBITMQ_URL` | the platform broker, from the secret provider. Turns on the IAM change feed (§6). Unset: no feed, and platform caches fall back to their 30 s expiry |

Ports: gRPC `:50051` (core's contract), `:8081` public OIDC issuer (token
endpoint, JWKS), and `:8082` probes and metrics. `:8080` is the human console
API and is **not** for core.

Probes: HTTP `GET :8082/livez` (liveness) and `GET :8082/readyz` (readiness),
and gRPC `grpc.health.v1.Health/Check` with service `""` (overall: database,
Redis and signing keys, refreshed every 5 s; `internal/server/grpc.go:282-297`).
Route traffic only to replicas that are ready.

## 2. Connect

- **Address:** `<auth-host>:50051`, TLS 1.2 or later, presenting core's client
  certificate (mutual TLS is mandatory, `internal/server/grpc.go:319-326`).
- **Protos:** `proto/maintainerd/auth/v1/*.proto` in this repository, package
  `maintainerd.auth.v1`, published two ways (ECO-040), both pinned to an auth
  release tag:
  - **Go stubs:** the nested module `github.com/maintainerd/maintainerd-auth/api`,
    package `github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1`
    (`authv1`). Each release `vX.Y.Z` also tags `api/vX.Y.Z`, so
    `go get github.com/maintainerd/maintainerd-auth/api@vX.Y.Z`. It depends only on
    `google.golang.org/grpc` and `google.golang.org/protobuf`.
  - **buf module** (other languages): the git input
    `https://github.com/maintainerd/maintainerd-auth.git#tag=vX.Y.Z,subdir=proto`.
    Generate from it with your own `buf.gen.yaml`; do not copy the files.

  Core's drift check (ECO-031, TST-021 case 1) compares against the module at
  the pinned tag.
- **Metadata:** `authorization: Bearer <token>` on every call except bootstrap.
  Send `x-request-id` to correlate logs; auth echoes it in the trailer
  (`internal/server/grpc_interceptors.go:168-177`).
- **Deadlines:** set one on every call, at most 60 s; the server cancels at 60 s
  (`grpc_interceptors.go:34`).

```go
import authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"

creds, _ := tlsconfig.ClientMTLS(caPEM, coreCertPEM, coreKeyPEM) // your helper
conn, err := grpc.NewClient("auth.internal:50051",
    grpc.WithTransportCredentials(credentials.NewTLS(creds)),
    grpc.WithPerRPCCredentials(controlToken), // section 4
)
setup := authv1.NewSetupServiceClient(conn)
```

## 3. Bootstrap (once)

Bootstrap uses the `x-setup-token` metadata, not a JWT. It opens only
`SetupService`. It closes for good when the system tenant becomes active, or
when `SETUP_WINDOW_TTL` passes (`internal/setup/service_setup.go:674-733`).
Every step is safe to repeat: `Ensure*` and `RegisterControlService` are
get-or-create and return `already_existed`.

Call in this order (the order `tests/integration/grpc_contract_test.go`
`TestSetupService_ContractOverGRPC` pins):

| # | RPC | Notes |
|---|---|---|
| 1 | `GetSetupStatus` | Resume from wherever a previous run stopped |
| 2 | `CreateTenant{name, display_name}` | The root (system) tenant, created `pending` |
| 3 | `RegisterControlService{name:"core", display_name, statements, policy_name}` | Creates core's service principal and its control policy. Send neither `statements` nor `allowed_actions` to get the default least-privilege policy (section 5, `seeder.DefaultControlPolicy`). To narrow it, send `statements`: every allow resource must be an `mrn:auth:` pattern, and denies may name `*`. `allowed_actions` is the legacy form and grants its actions on `*`; the two cannot be combined |
| 4 | `EnsureResourceAPI{service_name, name, identifier, permissions[]}` | Core's own API, such as `https://core.<platform>/api` with `core:agent:gateway`, so agents can get tokens for core (ECO-005) |
| 5 | `EnsureControlClient{name, service_name:"core", jwks or jwks_uri}` | Core's machine client, `private_key_jwt`, bound to the certificate this call presents (`bound_cert_thumbprint` in the reply; section 4). Store `oauth_client_id`. Leave `audience` empty: the control token must be minted without one (section 4) |
| 6 | `EnsureRole{name, permission_names[], assign_to_user_id}` | Optional roles for core's operators |
| 7 | `EnsureConsoleClient{name, domain, redirect_uris[], post_logout_redirect_uris[], api_identifiers[]}` | Optional: the core console SPA |
| 8 | `CreateAdmin{username, email, password, fullname}` | **Last.** The first platform operator. Setup locks once the system tenant becomes active |
| 9 | `CompleteSetup{}` | Idempotent. Answers `is_setup_complete: true` |

```sh
grpcurl -cacert ca.pem -cert core.pem -key core-key.pem \
  -H "x-setup-token: $SETUP_BOOTSTRAP_TOKEN" \
  -d '{"name":"core","display_name":"maintainerd core"}' \
  auth.internal:50051 maintainerd.auth.v1.SetupService/RegisterControlService
```

Once bootstrap has run, every mutating `SetupService` call except
`CompleteSetup` answers `AlreadyExists` ("setup is complete and locked").
`GetSetupStatus` keeps answering. When you resume a bootstrap, read
`GetSetupStatus` first and treat `is_setup_complete: true` as done.

## 4. The control credential

Core authenticates as its control client with `private_key_jwt` (RFC 7523) at
the issuer's token endpoint (`token_endpoint` in discovery, under
`/api/v1/oauth/` on `APP_PUBLIC_HOSTNAME`).

Rules:

- `grant_type=client_credentials`, **with no `audience` or `resource`**. gRPC
  accepts only a token whose `aud` equals its `client_id`
  (`grpc_interceptors.go:624-633`). A token minted for an API is that API's
  credential and is refused.
- The token carries `svc=core` and `sub_type=service`, plus the root tenant's
  `tenant_id`. It is a bearer token over mTLS. DPoP-bound tokens are refused on
  gRPC (`grpc_interceptors.go:619-622`).
- The control client is bound to core's certificate (RFC 8705). By default
  `EnsureControlClient` stores the thumbprint of the verified client
  certificate the bootstrap call arrived with, and returns it as
  `bound_cert_thumbprint`. A token presented on a connection with any other
  certificate, even one from the same CA, is refused as `Unauthenticated`
  (`enforceGRPCCertBinding`). Bootstrap with the certificate core will run
  with, or name another in `bound_cert_thumbprint` (the RFC 8705 SHA-256
  thumbprint: unpadded base64url, 43 characters). A re-run of
  `EnsureControlClient` never changes an existing binding (ECO-039).
- **Certificate renewal.** Update the binding first, then switch
  certificates: a platform operator sets the new thumbprint as the control
  client's `mtls_bound_cert_thumbprint` in the console (or a caller holding
  `client:update` sends it through `ClientService/UpdateClient` config), and
  core then reconnects with the new certificate. Core's own grant has no
  `client:update`, so core cannot move its binding by itself. Tokens minted
  before the switch stop working on the new connection; fetch a new one.
- Refresh the token before it expires. The SDK credentials do this with a
  30 s skew.

Go SDK (`github.com/maintainerd/sdk`):

```go
prov, err := auth.Discover(ctx, issuer, nil)
controlToken, err := sdk.PrivateKeyJWT(sdk.PrivateKeyJWTConfig{
    TokenEndpoint: prov.TokenEndpoint,
    ClientID:      oauthClientID, // from EnsureControlClient
    PrivateKeyPEM: corePrivateKeyPEM,
    KeyID:         "core-2026-12",
    // No Audience: gRPC requires aud == client_id.
})
// controlToken.Token(ctx) returns a cached, auto-refreshed bearer token.
```

JS SDK (`@maintainerd/maintainerd-sdk-javascript`):

```ts
import { discover, privateKeyJwt } from '@maintainerd/maintainerd-sdk-javascript'
const prov = await discover(issuer)
const control = privateKeyJwt({
  tokenEndpoint: prov.token_endpoint,
  clientId: oauthClientId,
  privateKeyPkcs8Pem: corePrivateKeyPem,
  keyId: 'core-2026-12',
})
const bearer = await control.token()
```

Neither SDK has a gRPC client for auth's control or PDP services **(gap)**
ECO-041. Wrap the token in your own `PerRPCCredentials` and require transport
security.

### Delegated (human-owned) calls

Some actions must be owned by a human: deleting a tenant or setting a status
other than a billing suspension or reactivation,
membership changes, the audit config, deleting roles and assigning user roles
(`internal/server/grpc_permissions.go:136-149`, `:182-191`, `:229-239`). For
these, core exchanges the operator's token (RFC 8693):

```
POST {token_endpoint}
grant_type=urn:ietf:params:oauth:grant-type:token-exchange
subject_token=<operator's access token>   subject_token_type=urn:ietf:params:oauth:token-type:access_token
actor_token=<core's control token>        actor_token_type=urn:ietf:params:oauth:token-type:access_token
+ core's private_key_jwt client authentication
```

The result has `sub` = the operator and `act.sub` = core's client. The
operator must hold the permission themselves (`grpc_interceptors.go:350-353`).
For step-up methods, the operator's token must be `acr=2` from a fresh MFA
step-up.

## 5. Operations by use case

Every call below uses the control token. Resources are MRNs,
`mrn:auth:<tenant-slug>::<type>/<id>`. Your control policy should allow each
action on the narrowest resource shown. Ask for nothing else.

| Use case | Calls | Action → minimum resource |
|---|---|---|
| Create a customer tenant | `TenantService/CreateTenant{name, display_name, description}` | `tenant:create` → `mrn:auth:*::tenant/*` |
| Read a tenant | `TenantService/GetTenant{tenant_id}`, `ListTenants` | `tenant:read` → `mrn:auth:<slug>::tenant/<uuid>` |
| Give the tenant its first owner | `TenantService/InviteTenantOwner{tenant_id, email}`: emails the invite; the invitee registers in that tenant and becomes its owner with `super-admin`. Refused (`AlreadyExists`) once the tenant has an owner, and for the root tenant (ECO-038) | `tenant:owner:invite` → `mrn:auth:*::tenant/*` |
| Tenant rate limit and maintenance | `TenantSettingService/GetRateLimitConfig`, `UpdateRateLimitConfig`, `GetMaintenanceConfig`, `UpdateMaintenanceConfig` | `tenant-setting:read` / `tenant-setting:update` → the tenant |
| Register a first-party app | `ServiceService/CreateService{tenant_id, name}` → `APIService/CreateAPI{tenant_id, service_id, name, identifier}` → `PermissionService/CreatePermission{tenant_id, api_id, name}` per permission | `service:create`, `api:create`, `permission:create` → `mrn:auth:<slug>::*` |
| The app backend's own machine policy | `PolicyService/CreatePolicy{document}` → `ServiceService/AssignServicePolicy` | `policy:create`, `service:policy:assign` |
| Provision a service client | `ClientService/CreateClient{tenant_id, name, client_type:"m2m", service_id, config}` → `AddClientAPIs` → `AddClientAPIPermissions` | `client:create`, `client:api:create`, `client:api:permission:create` → `mrn:auth:<slug>::client/*`. **(gap)** ECO-043: the two grant RPCs still ask for a delegated user and refuse the control token (`PermissionDenied`, "requires a user principal"); until it is fixed, an operator grants the API in the console |
| Keyless workload | `WorkloadIdentityFederationService/CreateWorkloadIdentityFederation{tenant_id, client_id, name, issuer_url, audience, subject_claim, subject_pattern}` | `workload-identity-federation:create` |
| Wire app roles | `RoleService/CreateRole`, `UpdateRole`, `AddRolePermissions` | `role:create`, `role:update`, `role:permission:create` → `mrn:auth:<slug>::permission/<app>:*` (each permission is checked, IAM-013) |
| Change or disable what core created | `UpdateService`, `SetServiceStatus`, `UpdateAPI`, `SetAPIStatus`, `UpdatePermission`, `SetPermissionStatus`, `UpdatePolicy`, `SetPolicyStatus`, `UpdateClient` (m2m), `UpdateWorkloadIdentityFederation`, `UpdateRole` (its `status` disables a role) | `service:update`, `api:update`, `permission:update`, `policy:update`, `client:update`, `workload-identity-federation:update` → `mrn:auth:<slug>::*`. No step-up for the bare control token (ECO-036); a delegated token still needs it. `is_system` records are refused. `SetClientStatus`, `SetRoleStatus` and `DeleteRole` still need a delegated operator |
| Delete what core created | `DeleteService`, `DeleteAPI`, `DeletePermission`, `DeletePolicy`, `RemoveServicePolicy` | `:delete` / `service:policy:remove`. Not in the default policy, which denies `*:delete`; the owner grants them explicitly in `statements`. No step-up for the bare control token |
| Suspend or reactivate a tenant for billing | `TenantService/SetTenantBillingStatus{tenant_id, status, reason}` | `tenant:status:billing` → `mrn:auth:*::tenant/*`. Control token, no step-up (IAM-033). `status` is `suspended` or `active` only; `reason` (required, at most 256 characters, one line) is written to the `tenant.set_billing_status` audit row with core's client as the caller. The root tenant is refused. Suspension revokes the tenant's sessions |
| Any other status, or delete a tenant | `SetTenantStatus`, `DeleteTenant` | delegated operator with step-up (section 4). The delegated call is judged on core's policy too, and the default policy grants no `tenant:update` and denies `tenant:delete`. A policy cannot tell a delegated call from a bare one, so `tenant:update` stays out of the default: it would let the bare token rename tenants. Grant `tenant:update` on `mrn:auth:*::tenant/*` in your `statements` if you accept that |
| Check a permission | section 6 | — |
| Introspect a token | `OAuthIntrospectionService/Introspect{token}` | none |

`CreateClient` config for a platform service's machine client. A
`client_credentials` client must declare `allowed_scopes`; an empty list is
refused:

```json
{
  "grant_types": ["client_credentials"],
  "allowed_scopes": ["storage:object:read"],
  "token_endpoint_auth_method": "private_key_jwt",
  "jwks_uri": "https://storage.internal/.well-known/jwks.json",
  "mtls_bound_cert_thumbprint": "8fQ2…43 base64url chars…"
}
```

A complete first-party app registration, `maintainerd-storage` in the root
tenant (`grpcurl` flags shortened):

```sh
T=<root tenant uuid>
grpcurl … -d '{"tenant_id":"'$T'","name":"storage","display_name":"Storage"}' …/maintainerd.auth.v1.ServiceService/CreateService
grpcurl … -d '{"tenant_id":"'$T'","service_id":"<svc>","name":"storage-api","identifier":"https://storage.platform.example/api"}' …/maintainerd.auth.v1.APIService/CreateAPI
grpcurl … -d '{"tenant_id":"'$T'","api_id":"<api>","name":"storage:object:read"}' …/maintainerd.auth.v1.PermissionService/CreatePermission
grpcurl … -d '{"tenant_id":"'$T'","name":"storage-backend","client_type":"m2m","service_id":"<svc>","config":{…}}' …/maintainerd.auth.v1.ClientService/CreateClient
```

The API `identifier` must equal the service's `AUTH_AUDIENCE`, and it is
unique across all tenants. An end-user-facing app's users (maintainerd-drive)
live in a dedicated regular tenant, never in the root tenant (ADR-0006 §4).

The control policy `RegisterControlService` writes when you send no
`statements` or `allowed_actions` (IAM-028, `seeder.DefaultControlPolicy`),
for a root tenant named `maintainerd`:

```json
{
  "version": "v1",
  "statement": [
    { "sid": "tenants", "effect": "allow",
      "action": ["tenant:create", "tenant:read", "tenant:status:billing", "tenant:owner:invite", "tenant-setting:read", "tenant-setting:update"],
      "resource": ["mrn:auth:*::tenant/*", "/maintainerd.auth.v1.*"] },
    { "sid": "first-party-apps", "effect": "allow",
      "action": ["service:create", "service:read", "service:update", "service:policy:assign",
                 "api:create", "api:read", "api:update",
                 "permission:create", "permission:read", "permission:update",
                 "policy:create", "policy:read", "policy:update",
                 "client:create", "client:read", "client:update", "client:api:create", "client:api:read",
                 "client:api:permission:create", "client:api:permission:read",
                 "role:create", "role:read", "role:update", "role:permission:create",
                 "workload-identity-federation:create", "workload-identity-federation:read",
                 "workload-identity-federation:update"],
      "resource": ["mrn:auth:maintainerd::*", "/maintainerd.auth.v1.*"] },
    { "sid": "no-destruction", "effect": "deny",
      "action": ["*:delete", "client:secret:*"], "resource": ["*"] }
  ]
}
```

`/maintainerd.auth.v1.*` is the gRPC method the interceptor's first PDP check
names; auth adds it to every allow statement you send. The MRN entries scope
the target: app provisioning reaches the root tenant only, and acting on a
customer tenant needs the action on that tenant's MRN. The `:update` actions
let core fix and disable the first-party apps it provisioned (ECO-036); the
services refuse edits of `is_system` records, so the instance's own objects
and core's control policy are out of reach. `service:policy:remove` and every
`:delete` are not granted; an owner who wants core to clean up grants them in
its own `statements`, which replace the default policy, deny included.

## 6. Authorization decisions (PDP)

Any service client may ask. Over gRPC:

```
maintainerd.auth.v1.AuthorizationService/Authorize
{ "principal": "", "principal_type": "service", "action": "storage:object:read",
  "resource": "mrn:storage:acme::bucket/photos" }
→ { "allowed": true, "reason": "matched allow", "policy_version": "v3a9…", "matched_statements": ["read-photos"] }
```

- An empty `principal` asks about the caller. To ask about another service
  (`principal_type: "service"`) or a user (`principal_type: "user"`, principal
  = user UUID), the caller needs `policy:decision:query` on
  `mrn:auth:<slug>::service/<name>` or `::user/<uuid>`.
- Semantics: default deny, explicit deny wins, no conditions
  (`internal/iam/policy_evaluator.go:56-117`).
- A user is judged on the policies attached to their roles **and** on the
  role permissions their access token's `permissions` claim is built from
  (IAM-029), in one evaluation. Each active permission an active role holds
  on an active API is an implicit allow of exactly that action on
  `mrn:<the API's service name>:<the user's tenant slug>:*:*`, listed in
  `matched_statements` as `rbac.<permission with dots>` (for example
  `rbac.storage.object.read`). It never reaches another tenant, another
  service, platform scope (`mrn:<svc>:::…`) or a non-MRN resource, and a
  role-policy deny still wins. The token-side narrowing by a client's
  `client_permissions` and the API's "permissions in token" switch apply to
  tokens only: the PDP answers what the user holds. A service name that is not
  an MRN segment (lowercase letters, digits, hyphens) places its permissions
  nowhere, so they grant nothing here.
- `Unavailable` means the decision could not be evaluated. Fail closed.
- A keyless workload (workload identity federation) asks the token exchange
  for `audience=<its client_id>` to get a token for auth itself: the PDP, the
  policy bundle and introspection accept only `aud == client_id`. Its token
  for the federation's API is that API's credential and is refused here
  (ECO-042).

REST twin, on the **internal** port: `POST /api/v1/authorize` with the same
body, and `GET /api/v1/services/me/policy-bundle` (ETag, `If-None-Match`,
`Cache-Control: max-age=30`). It uses the same token rules
(`internal/iam/routes.go`, `PDPRoute`) and the same per-principal budget as
the gRPC decision point (section 9): past it, `429` with `Retry-After`.

To evaluate locally, fetch the policy bundle
(`AuthorizationService/GetMyPolicyBundle{if_none_match}` → `{bundle, etag,
not_modified}`). It is the calling service's own bundle: the service and its
tenant come from the token, and the request names neither. It is served
wherever `Authorize` is, a runtime-only instance (`GRPC_ENABLED` without the
control plane) included (IAM-031). `ServiceService/GetMyPolicyBundle` is the
deprecated twin: same answer, served only with the control plane, removed in
the release after the one that adds its replacement. Refresh the bundle on
IAM change events (below), or every 30 s.

### IAM change events

Platform services learn that a cached decision or bundle may be stale from the
**platform feed** on the message broker, not from webhooks (IAM-032). It is
the AWS EventBridge pattern: every tenant's IAM changes go to one bus, and the
platform binds to it.

- **On when** `CONTROL_PLANE_ENABLED=true` and `RABBITMQ_URL` is set (§1).
  Standalone instances never publish it; their tenants opt in per event route.
- **Where:** topic exchange `maintainerd-auth.events`, routing key = event
  type. Bind your own queue, e.g. `iam.#`, `role.#`, `user.role_*` or one key
  per type below. The broker credential is platform infrastructure: auth
  grants nothing on it, and core needs no new action in its policy.
- **What:** every tenant's events of these types, whatever the tenant's own
  webhooks, routes or event-type switches say (a tenant cannot mute the
  platform's invalidation); only the operator's global `event_types.is_active`
  switch stops one:
  `iam.policy.updated`, `policy.deleted`, `iam.service.policy.assigned`,
  `iam.service.policy.removed`, `iam.role.policy.attached`,
  `iam.role.policy.detached`, `role.updated`, `role.deleted`,
  `role.permissions_changed`, `permission.updated`, `permission.deleted`,
  `api.status_changed`, `api.deleted`, `service.status_changed`,
  `service.deleted`, `user.role_assigned`, `user.role_removed`,
  `user.status_changed`, `user.deleted`. The list is pinned to this page by
  `TestPlatformFeed_DocumentedInCoreContract`.
- **Body:** the thin JSON envelope (`event_id`, `event_type`, `event_version`,
  `tenant_id` as the public tenant UUID, `subject_id`, `subject_type`,
  `actor_user_id`, `occurred_at`); identifiers only, never values. For
  `iam.role.policy.*` the subject is the role; a policy's link changes name the
  service, a policy's own changes the policy.
- **Semantics:** written in the same transaction as the change (an event
  exists exactly when the change committed), delivered at least once,
  unordered. Dedupe on `event_id`; on any event for a tenant, drop that
  tenant's cached decisions (or refetch the bundle with `If-None-Match`).
  Keep the 30 s bundle expiry as the backstop for a missed message.
- **Not over gRPC:** auth serves no event or webhook RPC to core. Webhooks stay
  a per-tenant, human-managed console feature, and an endpoint registered in
  the root tenant would only see root-tenant events.

## 7. Errors

gRPC status codes (`internal/platform/apperror/grpc.go:60-72`). Every error
carries `google.rpc.ErrorInfo{reason, domain:"maintainerd.auth"}`. Validation
errors add `google.rpc.BadRequest`, and throttling adds `google.rpc.RetryInfo`.

| Code | Meaning for core | Retry? |
|---|---|---|
| `Unauthenticated` | Bad, expired or wrong-audience token, DPoP-bound token, wrong certificate, bad setup token | Refresh the token once, then stop |
| `PermissionDenied` | Your policy does not allow it, step-up or a delegated user is required, tenant not active, method not on the contract | No |
| `FailedPrecondition` | Control plane off, or the instance is not `INSTANCE_ROLE=system` | No: wrong instance |
| `InvalidArgument` | Validation; see `BadRequest.field_violations` | No |
| `NotFound` | Missing, or in a tenant you may not see (auth never says which) | No |
| `AlreadyExists` | Natural key taken, or setup locked | No: read back (section 8) |
| `Aborted` | A call with the same `request_id` is still running | Yes, with backoff |
| `ResourceExhausted` | Rate limit | Yes, after `RetryInfo.retry_delay` |
| `Unavailable` | Database, Redis or PDP unavailable | Yes, with backoff |
| `DeadlineExceeded` | Over 60 s | Reads only |
| `Internal` | Bug | No; report it with the `x-request-id` |

The token endpoint answers RFC 6749 errors: `{"error":"invalid_client","error_description":"…"}`
(`internal/platform/apperror/oauth_error.go:13-26`). The REST PDP uses the
envelope `{"success":false,"error":"…","code":"…"}`
(`internal/platform/response/response.go:36-43`).

## 8. Idempotency

Every step converges (ECO-037, Google AIP-155):

- **Bootstrap:** `Ensure*` and `RegisterControlService` are get-or-create and
  say `already_existed`. `CompleteSetup` is idempotent.
- **After bootstrap:** every `Create*` core calls (`TenantService/CreateTenant`,
  `ServiceService/CreateService`, `APIService/CreateAPI`,
  `PermissionService/CreatePermission`, `PolicyService/CreatePolicy`,
  `RoleService/CreateRole`, `ClientService/CreateClient`,
  `WorkloadIdentityFederationService/CreateWorkloadIdentityFederation`) takes
  an optional `request_id`, a UUID core generates once per intended object and
  keeps for every retry of it:
  - a repeat by the same principal within 24 hours returns the first response
    and creates nothing;
  - a repeat with a different request body is `InvalidArgument`;
  - a repeat while the first call is still running is `Aborted`: retry it;
  - a failed create is not remembered, so its retry runs again;
  - a replayed `CreateClient` never carries `client_secret`: the store keeps
    no secret. Machine clients use `private_key_jwt`, which has none.
  The record lives in Redis; an instance without Redis refuses a `request_id`
  with `FailedPrecondition` rather than ignore it.
- **Without a `request_id`**, a taken natural key answers `AlreadyExists`.
  `CreateAPI` names the existing API in `ErrorInfo.metadata["existing_id"]`
  when core may read it (`api:read` on it); read it back with `GetAPI`. For
  the others, list by natural key (tenant `name`, service `name`, API
  `identifier`, client `name`) and compare. If the object differs from your
  spec, report drift; do not delete and recreate (ECO-006).
- `AssignServicePolicy`, `AddClientAPIs` and `AddRolePermissions` may be
  repeated safely.

## 9. Retries and limits

- Exponential backoff with jitter, starting at 200 ms with a 30 s cap, on
  `Unavailable`, `ResourceExhausted` and `Aborted` only. Keep 3 attempts for writes, each with the same `request_id` (section 8).
- Each principal (tenant + service, else client) may make
  `GRPC_RATE_LIMIT_PER_MINUTE` calls per minute (default 600) in a fixed
  window. The count lives in Redis, so the budget is shared by every auth
  replica (IAM-030). If Redis fails, each replica falls back to its own
  in-memory window of the same size; it never stops serving.
- The decision point (`AuthorizationService/Authorize`,
  `AuthorizationService/GetMyPolicyBundle`, the deprecated
  `ServiceService/GetMyPolicyBundle`, `OAuthIntrospectionService/Introspect`,
  and the REST `POST /api/v1/authorize` and
  `GET /api/v1/services/me/policy-bundle`) is charged to that same budget,
  unless the operator sets `PDP_RATE_LIMIT_PER_MINUTE`, which gives it a
  budget of its own so a hot PDP path cannot starve orchestration. REST and
  gRPC decisions share one count, so switching transport buys nothing.
- Past the budget, gRPC answers `ResourceExhausted` with
  `google.rpc.RetryInfo.retry_delay` set to the rest of the window; REST
  answers `429` with `Retry-After`. Failed authentication is budgeted per
  peer IP, also in Redis. Keep core's own client-side limit below the
  budget (`internal/server/grpc_interceptors.go`, `grpcLimiter`).
- Messages are limited to 10 MiB (`grpc.go`, `grpcServerOptions`). Page
  every `List*` with its `pagination` field.
- One connection may hold `GRPC_MAX_CONCURRENT_STREAMS` concurrent calls
  (default 100); grpc-go queues the rest on the client until a slot frees.
  Keep one long-lived connection per auth endpoint and let the load balancer
  spread calls; open a second connection only when 100 in flight is not
  enough.
- Keepalive (`grpc.go`, `grpcConnectionLimits`): auth closes a connection
  idle for 5 minutes and recycles every connection after 30 minutes, with
  1 minute for calls in flight to finish, so reconnect transparently (grpc-go
  does). Client keepalive pings must be at least 10 s apart, or auth answers
  `GOAWAY too_many_pings`; pings on an idle connection are allowed.

## 10. Versioning

- The package is `maintainerd.auth.v1`. Only additive changes are made to it;
  `buf breaking` runs on every PR (`Makefile:27-31`). New fields are optional.
  Unknown enum values and fields must be ignored by core.
- A breaking change ships as `maintainerd.auth.v2` beside `v1`. `v1` is served
  for at least one minor release after `v2` is announced in `CHANGELOG.md`.
- Pin core to an auth release tag: `github.com/maintainerd/maintainerd-auth/api`
  at the matching `api/vX.Y.Z` (section 2), or the buf git input at `vX.Y.Z`.
  The module follows auth's version; only additive changes reach it within
  `v1`. CI regenerates the stubs on every PR and fails if the committed code
  drifts from `proto/` (`make proto-check`).
- Token claims follow [integration.md §5](../integration.md#5-verify-tokens-in-your-api).
  Auth mints `tenant_id` and `permissions`, never `tenant`, `tenant_slug` or
  `permissions_by_service` (ECO-008).

## 11. SDKs

| Need | Go (`github.com/maintainerd/sdk`) | JS (`@maintainerd/maintainerd-sdk-javascript`) |
|---|---|---|
| Discovery | `auth.Discover(ctx, issuer, nil)` | `discover(issuer)` |
| Control token (`private_key_jwt`) | `sdk.PrivateKeyJWT(sdk.PrivateKeyJWTConfig{…})` | `privateKeyJwt({…})` |
| Secret-based service token | `sdk.ClientCredentials(sdk.ClientCredentialsConfig{…})` | `clientCredentials({…})` |
| Verify tokens core receives (agents, console) | `auth.NewVerifier(ctx, jwksURL, issuer, audience)` with `ExpectedTenant`; `authz.Resolve` for the HTTP/gRPC guard | `new TokenVerifier({jwksUri, issuer, audience, expectedTenant})` |
| Introspect or revoke over HTTP | `auth.Introspect`, `auth.Revoke` (secret-based clients) | `introspect`, `revoke` |
| PDP, policy bundle, control RPCs | **none** (ECO-041): use the `authv1` stubs from `github.com/maintainerd/maintainerd-auth/api` (section 2) | **none** (ECO-041) |

The Go module path does not resolve outside the maintainerd workspace yet
(ECO-023).

## 12. The contract, method by method

Every `maintainerd.auth.v1` method core's credentials reach, and nothing else.
`TestCoreContract_*` in `internal/server/grpc_core_contract_test.go` holds the
interceptor to this table, and `TestCoreContract_UseCases` in
`tests/integration/grpc_core_contract_test.go` runs it against a real instance
(TST-029). A method that joins or leaves a row fails both.

| Credential | Methods |
|---|---|
| Bootstrap token | `SetupService/GetSetupStatus`, `SetupService/CreateTenant`, `SetupService/RegisterControlService`, `SetupService/EnsureResourceAPI`, `SetupService/EnsureControlClient`, `SetupService/EnsureRole`, `SetupService/EnsureConsoleClient`, `SetupService/CreateAdmin`, `SetupService/CompleteSetup` |
| Control token | `TenantService/CreateTenant`, `TenantService/GetTenant`, `TenantService/ListTenants`, `TenantService/SetTenantBillingStatus`, `TenantService/InviteTenantOwner`, `TenantSettingService/GetRateLimitConfig`, `TenantSettingService/UpdateRateLimitConfig`, `TenantSettingService/GetMaintenanceConfig`, `TenantSettingService/UpdateMaintenanceConfig`, `ServiceService/CreateService`, `ServiceService/AssignServicePolicy`, `ServiceService/ListServices`, `ServiceService/GetService`, `APIService/CreateAPI`, `APIService/ListAPIs`, `APIService/GetAPI`, `PermissionService/CreatePermission`, `PermissionService/ListPermissions`, `PermissionService/GetPermission`, `PolicyService/CreatePolicy`, `PolicyService/ListPolicies`, `PolicyService/GetPolicy`, `PolicyService/ListPolicyServices`, `ClientService/CreateClient`, `ClientService/AddClientAPIs`, `ClientService/AddClientAPIPermissions`, `ClientService/ListClients`, `ClientService/GetClient`, `ClientService/ListClientAPIs`, `ClientService/ListClientAPIPermissions`, `WorkloadIdentityFederationService/CreateWorkloadIdentityFederation`, `WorkloadIdentityFederationService/ListWorkloadIdentityFederations`, `WorkloadIdentityFederationService/GetWorkloadIdentityFederation`, `RoleService/CreateRole`, `RoleService/UpdateRole`, `RoleService/AddRolePermissions`, `RoleService/ListRoles`, `RoleService/GetRole`, `RoleService/ListRolePermissions`, `ServiceService/UpdateService`, `ServiceService/SetServiceStatus`, `APIService/UpdateAPI`, `APIService/SetAPIStatus`, `PermissionService/UpdatePermission`, `PermissionService/SetPermissionStatus`, `PolicyService/UpdatePolicy`, `PolicyService/SetPolicyStatus`, `ClientService/UpdateClient`, `ClientService/SetClientStatus`, `WorkloadIdentityFederationService/UpdateWorkloadIdentityFederation` |
| Any service token | `AuthorizationService/Authorize`, `AuthorizationService/GetMyPolicyBundle`, `ServiceService/GetMyPolicyBundle` (deprecated, IAM-031), `OAuthIntrospectionService/Introspect`, `TenantService/GetDefaultTenant` |
| Delegated operator with step-up | `TenantService/SetTenantStatus`, `TenantService/DeleteTenant`, `TenantService/AddTenantMember`, `TenantService/UpdateTenantMemberRole`, `TenantService/RemoveTenantMember`, `TenantSettingService/UpdateAuditConfig` |
| Refused to the control token (destruction; ECO-036 keeps it human-only) | `APIService/DeleteAPI`, `PolicyService/DeletePolicy`, `PermissionService/DeletePermission`, `ServiceService/DeleteService`, `ServiceService/RemoveServicePolicy` |
| Reached by the grant but on no use case (may only shrink) | `TenantService/ListTenantMembers` (through `tenant:read`), `TenantSettingService/GetAuditConfig` (through `tenant-setting:read`) |

The minimum grant behind the control-token row: `tenant:create`, `tenant:read`, `tenant:status:billing`, `tenant:owner:invite`, `tenant-setting:read`, `tenant-setting:update`, `service:create`, `service:read`, `service:update`, `service:policy:assign`, `api:create`, `api:read`, `api:update`, `permission:create`, `permission:read`, `permission:update`, `policy:create`, `policy:read`, `policy:update`, `client:create`, `client:read`, `client:update`, `client:api:create`, `client:api:read`, `client:api:permission:create`, `client:api:permission:read`, `role:create`, `role:read`, `role:update`, `role:permission:create`, `workload-identity-federation:create`, `workload-identity-federation:read`, `workload-identity-federation:update`.

`ClientService/AddClientAPIs` and `ClientService/AddClientAPIPermissions` pass
the interceptor with the control token, then their handlers refuse it **(gap)**
ECO-043.

Every other method, including all of `UserService` and `UserProfileService`,
answers `PermissionDenied` (or `Unauthenticated` for `SetupService` without
the bootstrap token) to the control token.

## Owner decisions (2026-12-06)

1. **Suspension for billing: core may.** Core can suspend and reactivate a customer tenant on its own, through a narrow, audited action that allows only `suspended` and `active` (IAM-033), the way AWS suspends an account. Deleting a tenant stays human-only, with a delegated operator token and step-up.
2. **The owner of a customer tenant** is the platform user who signed up through core, like an AWS account's root user. Core gives that user ownership through the owner-invite RPC (ECO-038).
3. **End users of first-party end-user apps** (drive and the ones after it) live in one shared end-user tenant, like one Google Account across Google's apps. Not one tenant per app. Developer apps keep their users in the developer's own tenant.
4. **Order of work:** IAM-028 (scope core's control policy) lands before ECO-036 (machine edits without step-up) and before IAM-033, so core's reach never widens while its policy is still `Resource: ["*"]`.
