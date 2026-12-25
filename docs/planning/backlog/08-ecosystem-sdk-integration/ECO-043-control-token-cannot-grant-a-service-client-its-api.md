# ECO-043: Core's control token cannot grant a service client its API: AddClientAPIs and AddClientAPIPermissions pass the interceptor, then their handlers demand a delegated user

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by `TestCoreContract_UseCases`) |
| Mode | Ecosystem |
| Component | `internal/client/handler_client_grpc.go`, `internal/client/service_client_api.go` |
| Standard | ADR-0006 §2 ("Provision a service client") |
| Found | TST-029 contract suite, 2026-12-07 |

## Summary
ADR-0006 §2 lists `CreateClient` → `AddClientAPIs` → `AddClientAPIPermissions` as one use case core runs with its control token. `CreateClient` admits a service principal for a service-bound m2m client in its own tenant (`clientMutationActor`). The two grant RPCs do not: they resolve the actor through `clientActorUserUUID`, which refuses any token without a delegated user ("client changes requires a user principal"). The interceptor lets the call through (`client:api:create`, `client:api:permission:create` are granted), so the refusal comes from the handler after authorization.

## Evidence
- `internal/client/handler_client_grpc.go` `AddClientAPIs` and `AddClientAPIPermissions` call `clientActorUserUUID` (`middleware.GRPCActorUUID`).
- `internal/client/service_client_api.go` `AddClientAPIs` / `AddClientAPIPermissions` run `requireActorTenantAccess` on a user UUID.
- `tests/integration/grpc_core_contract_test.go` `TestCoreContract_UseCases` pins today's refusal and names this ticket.

## Impact / failure scenario
Core provisions a platform service's machine client and cannot give it the API audience or the permissions it needs. The client exists, authenticates, and gets no token for its API, so the service cannot run until an operator wires the grant in the console.

## Recommended fix
Extend the `clientMutationActor` exception (service-linked pattern) to the two grant RPCs, with the same limits: the target client is m2m and service-bound, and the token's tenant is the target tenant. The service layer takes a `ClientActor` as `Create` does, and attributes the audit row to the service.

## Acceptance criteria
- [x] `TestCoreContract_UseCases` grants the API and its permission with the control token, and the gap assertions are removed.
- [x] A service token still cannot grant APIs to a non-m2m or unbound client, or to a client in another tenant.

## Related
TST-029, ECO-036, ECO-037. Contract: `docs/integration/core.md` §5 and §12.

## Fix 2026-12-25
- **Handler** (`handler_client_grpc.go`): `AddClientAPIs` and `AddClientAPIPermissions` resolve their actor with `clientGrantActor`. A delegated user is still preferred; a bare service principal is admitted only when its token's tenant is the target tenant. The remove RPCs keep requiring a user.
- **Service** (`service_client_access.go`, `service_client_api.go`): both methods take a `ClientActor`. `clientForGrant` refuses a service principal any client that is not m2m, not bound to a service, or `is_system`, so core cannot widen its own control client.
- **Escalation boundary.** A client's permissions reach its tokens, and a service holds none to compare with, so the human containment rule cannot apply. As for role wiring (IAM-013), the service's policy must allow the call's action on `mrn:auth:<tenant>::permission/<name>` for each permission; with no authorizer it fails closed. A policy limited to `client/*` must add the permissions it may grant (core.md §5). The default control policy covers the whole root tenant and needs no change.
- **Audit attribution** (`internal/server/grpc_audit_interceptor.go`). The contract test showed both rows without a caller: the interceptor took every RPC whose verb it did not know for a read, and `Add*`, `Force*` and `Verify*` were unknown. `AddRolePermissions`, `AddTenantMember`, `ForceUserPasswordChange`, `VerifyUserEmail` and `VerifyUserPhone` were affected too, and a refused call to any of them left no row. The verbs are now one table, and `TestGRPCAuditTarget_CoversEveryMutatingRPC` walks every registered RPC.

**Tests:** `TestClientGRPCHandler_GrantActor`, `TestClientService_Grants_ServiceActor`, `TestGRPCAuditTarget_CoversEveryMutatingRPC`; integration `TestCoreContract_UseCases` (both grants, their audit rows, and the refusals for a login client and core's own client). Each new guard was removed in turn and a unit test failed.

**DB:** none
