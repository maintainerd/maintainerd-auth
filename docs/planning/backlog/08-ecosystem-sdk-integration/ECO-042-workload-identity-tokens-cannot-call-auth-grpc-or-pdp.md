# ECO-042: A workload that authenticates through workload identity federation gets a token for its API audience, which auth's own gRPC and PDP refuse (aud must equal client_id)

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Likely (both rules traced in code; the end-to-end exchange-then-call path was not run) |
| Mode | Ecosystem |
| Component | `internal/federation/service_workload_exchange.go`, `internal/server/grpc_interceptors.go`, `internal/iam/handler_authorization.go` |
| Standard | RFC 8693 §2.1 (`audience`), RFC 9068 §4 |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Keyless workloads are part of core's contract (`CreateWorkloadIdentityFederation`). The exchange mints a token whose `aud` is the federation's registered API audience, never the client id. Auth's gRPC surface and REST PDP accept only `aud == client_id`. A keyless workload can therefore call other services but never auth itself: no PDP, no policy bundle, no introspection.

## Evidence
- The exchange uses the federation's audience: `internal/federation/service_workload_exchange.go:244-252`, `:761-771`.
- gRPC refuses any other audience: `internal/server/grpc_interceptors.go:624-633`. The REST PDP refuses it too: `internal/iam/handler_authorization.go:199-207`.

## Impact / failure scenario
A platform service provisioned keyless must also hold a key or secret just to ask the PDP, which defeats the federation.

## Root cause
The aud rule (a token for an API is that API's credential) is right. Federation has no way to ask for a self-audience token.

## Recommended fix
Let a federation request the self audience: when the exchange names `audience=<client_id>` (or names none and the federation is marked `allow_self_audience`), mint `aud = client_id`. Keep refusing any other API the federation is not registered for.

## Acceptance criteria
- [ ] A WIF-exchanged token with `aud = client_id` can call `AuthorizationService/Authorize`.
- [ ] A WIF token for an API audience is still refused by auth's gRPC.

## Tests to add
- `internal/federation/service_workload_exchange_test.go` for the self audience; a gRPC interceptor test with such a token.

## Related
IAM-020, ECO-041. Contract: `docs/integration/core.md` §5.
