# ECO-043: Core's control token cannot grant a service client its API: AddClientAPIs and AddClientAPIPermissions pass the interceptor, then their handlers demand a delegated user

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
- [ ] `TestCoreContract_UseCases` grants the API and its permission with the control token, and the gap assertions are removed.
- [ ] A service token still cannot grant APIs to a non-m2m or unbound client, or to a client in another tenant.

## Related
TST-029, ECO-036, ECO-037. Contract: `docs/integration/core.md` §5 and §12.
