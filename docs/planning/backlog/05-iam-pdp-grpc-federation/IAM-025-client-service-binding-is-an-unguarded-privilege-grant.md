# IAM-025: Binding a new m2m client to a service needs only `client:create` — no step-up, no containment, no is_system check — so it hands over that service's whole policy bundle, including the orchestrator's control service

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code). Using the minted token on the control plane still needs gRPC reach and, with `CONTROL_PLANE_ENABLED`, a client certificate from the deployment CA. |
| Mode | Ecosystem |
| Component | `internal/client/service_binding.go`, `internal/client/service_client.go` (Create/Update), `internal/client/routes.go`, `internal/oauth/service_token.go` (client_credentials `svc`), `internal/server/grpc_interceptors.go` |
| Standard | NIST SP 800-53 AC-6(1)/(10) (least privilege, prohibit privilege escalation); OWASP ASVS 4.0.3 V4.1.3 |
| Found | Re-audit 2026-11-28 |

## Summary
A client bound to a service gets the `svc` claim on its client_credentials tokens. `svc` is the principal the gRPC PDP and the policy bundle resolve, so binding is a grant of every policy attached to that service. The code says so itself, but the only checks are "m2m", "same tenant" and "active". There is no step-up on create, no "you cannot grant what you do not hold" rule, and no refusal for system services. In the system tenant, an admin holding only `client:create` can create an m2m client bound to the orchestrator's control service, receive its secret in the create response, and act as the orchestrator on gRPC.

IAM-002 covers the other edge into the same principal (attaching a policy to a service). This ticket is the client → service edge, which needs even less privilege.

## Evidence
The binding is described as a privilege grant. `internal/client/service_binding.go:21-31`
```go
// Binding a client to a service is what makes its tokens carry the `svc` claim, and
// `svc` is the principal the policy bundle and the gRPC authorizer resolve. It is
// therefore a privilege grant, not a label:
```
But `resolveServiceBinding` (`:40-71`) only checks client type, tenant and status. It never reads `is_system`, never compares the service's policies with the actor's permissions, and has no actor parameter at all.

Create calls it (`internal/client/service_client.go:659`). The route needs only `client:create`, with no step-up. `internal/client/routes.go:43-44`
```go
r.With(middleware.PermissionMiddleware([]string{"client:create"})).
    Post("/", ClientHandler.Create)
```
Every other client edit is step-up gated (`routes.go:37,46-77`), and so is attaching a permission to a role (`internal/iam/routes.go:170-176`).

client_credentials stamps the bound service as the principal. `internal/oauth/service_token.go:618-625`
```go
if client.Service != nil && client.Service.Name != "" {
    subject = client.Service.Name
    serviceName = client.Service.Name
    subjectType = "service"
}
opts.Service = serviceName
```
The gRPC PDP authorizes on that name (`internal/server/grpc_interceptors.go:290-298`). The setup control policy allows the orchestrator actions on `Resource:["*"]` (`internal/setup/service_setup_provision.go:946-951`). A service principal skips the role-escalation guard by design (`internal/iam/service_role.go:772-789`), and a system-tenant token may act on every tenant (`internal/iam/grpc_helpers.go:95-114`).

## Impact / failure scenario
1. A system-tenant operator holds `client:create` but not `role:*`, `tenant:*` or `client:secret:*`.
2. They `POST /api/v1/clients` with `client_type=m2m` and `service_id=<control service UUID>`. No step-up prompt. The response carries the new secret.
3. They run client_credentials and get a token with `svc=<control service>`.
4. Over gRPC (with a CA-issued client cert) they can call every RPC the control policy allows, in every tenant, including role wiring without the containment check.

Inside a regular tenant the same move gives the creator any policy-bearing service of that tenant.

## Root cause
The containment rule was written for role/permission/user edges. Service binding was added later as "a label on the client" and its privilege meaning was documented but not enforced.

## Recommended fix
- Gate binding like `service:policy:assign`: when a create or update request sets `service_id`, require `service:policy:assign` (or a new `client:service:bind`) and `RequireStepUp`. Unbound m2m client creation keeps today's `client:create`-only route.
- Containment: refuse the binding unless every allow action in the target service's active policies is held by the human actor (`EffectivePermissionNames`), the same rule IAM-002 proposes for policy attachment. Reuse one helper for both edges.
- Refuse binding to the setup control service (mark it `is_system`, see IAM-002) from REST and gRPC. Setup's `EnsureControlClient` keeps its own path.

Preserved behaviour: m2m-only, same-tenant and active-service checks; service principals binding inside their own tenant on gRPC; setup's control-client provisioning; client_credentials `svc` stamping.

## Acceptance criteria
- [ ] Creating or updating a client with `service_id` without step-up is refused (REST).
- [ ] An actor who does not hold the service's policy actions cannot bind a client to it.
- [ ] Binding to the control service is refused outside setup.
- [ ] Creating an unbound m2m client still needs only `client:create`.

## Tests to add
- `service_client_test.go`: create with binding by an actor lacking an action in the service's policy → forbidden; binding to an is_system service → validation error.
- `routes_test.go` (client): `POST /clients` with `service_id` requires step-up; without `service_id` it does not.
- `grpc` client handler test: a service principal may still bind inside its own tenant.

## Related
IAM-002 (policy attachment skips containment — same principal, other edge), IAM-016 (principal identified by mutable name), IAM-013 (action-only gRPC authorization).

## Fix 2026-11-28
- `internal/client/service_binding.go`: `resolveServiceBinding` returns the bound service, including `is_system`. A new `assertServiceBindingWithinActorAuthority` (`service_client.go`) refuses a human binding to a system service, which covers the orchestrator's control service and the setup-provisioned catalog services. It also requires the human to hold every allow action in the service's attached policies. It reads the policies via the new `GrantAuthorityRepository.ServicePolicyDocuments`, which counts inactive policies (fail closed). It reuses `assertClientGrantWithinActorAuthority` and `shared.PolicyAllowActions`, the same helper as IAM-002. It runs on Create, and on Update only when the binding actually changes.
- REST `POST /clients`: when the body sets `service_id`, the handler runs `middleware.RequireStepUp` inline (`passesStepUp`). An unbound client still needs only `client:create`. `PUT` was already step-up gated.
- Preserved: m2m-only/same-tenant/active checks; service principals binding on gRPC (PDP-gated, Core's steward); setup's `EnsureControlClient` (own path); client_credentials `svc` stamping.
- Not done: an extra `service:policy:assign` permission gate. Containment plus step-up already covers the acceptance criteria.
- Tests: `TestClientService_Create_HumanServiceBindingContainment` and `TestClientHandler_Create_ServiceBindingRequiresStepUp`. Both fail without the fix (overlay).
