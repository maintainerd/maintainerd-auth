# ECO-039: Core's control client is not bound to core's certificate by default: EnsureControlClient cannot set the thumbprint, so the binding is a manual step

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `proto/maintainerd/auth/v1/setup.proto`, `internal/setup/service_setup_provision.go`, `internal/server/grpc_interceptors.go` |
| Standard | RFC 8705 §3 (certificate-bound access tokens) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
The control token is the strongest machine credential on the platform. The gRPC surface can bind a client's tokens to one client certificate (`mtls_bound_cert_thumbprint`), but the binding is opt-in, and `EnsureControlClient`, the only way core creates its client, has no field for it. Without it, anyone who obtains a control token and any certificate from the deployment's CA (another workload's, for example) can act as core.

## Evidence
- `EnsureControlClientRequest` fields: `name`, `display_name`, `service_name`, `jwks`, `jwks_uri`, `audience` (`proto/maintainerd/auth/v1/setup.proto:149-173`). No thumbprint.
- The binding check is skipped for clients without a thumbprint (`internal/server/grpc_interceptors.go:290-297`, "opt-in per client").
- The bootstrap call already arrives over verified mTLS (`grpc_interceptors.go:571-587` reads the peer's verified chain).

## Impact / failure scenario
A leaked control token is usable from any workload that holds a certificate from the platform CA, for the token's lifetime.

## Root cause
Certificate binding was added after the setup RPCs and only exposed through client config.

## Recommended fix
- In `EnsureControlClient`, store the RFC 8705 thumbprint of the **bootstrap caller's verified client certificate** as `mtls_bound_cert_thumbprint`, unless the request names another one in a new `bound_cert_thumbprint` field (for a planned certificate change).
- Document certificate renewal in `docs/integration/core.md` §4: update the thumbprint first (through the new field or a `ClientService.UpdateClient` config change), then switch certificates.

## Acceptance criteria
- [ ] After bootstrap, the control client has a thumbprint equal to the bootstrap peer's certificate.
- [ ] A control token on a connection with another certificate of the same CA is `Unauthenticated`.

## Tests to add
- Extend `TestSetupService_ContractOverGRPC` and `TestGRPCCertBinding_RealTLSListener` (`tests/integration/grpc_contract_test.go`).

## Related
TST-021 case 9, ECO-031. Contract: `docs/integration/core.md` §4.

## Fix 2026-12-07
- `proto/maintainerd/auth/v1/setup.proto`: additive `EnsureControlClientRequest.bound_cert_thumbprint` (7) and `EnsureControlClientResponse.bound_cert_thumbprint` (6). `buf breaking` against `main` passes.
- `internal/setup/service_setup_provision.go`: `controlClientCertBinding` picks the named thumbprint (validated: unpadded base64url SHA-256) or the bootstrap caller's verified certificate, stored as `mtls_bound_cert_thumbprint` on the new client. An existing client keeps its binding and reports it. Without a client certificate (only an in-process caller; the control plane forces mTLS) the client stays unbound.
- `internal/setup/handler_setup_grpc.go` passes the peer thumbprint from `grpcutil.PeerCertThumbprint`, moved from `internal/server` so both share one RFC 8705 implementation (tests moved to `internal/platform/grpcutil/peer_test.go`).
- Tests: `TestControlClientCertBinding`, `TestEnsureControlClientRefusesAMalformedThumbprint`, `TestSetupGRPCHandler_EnsureControlClientBindsThePeerCertificate`, and the integration `TestCoreContract_ControlClientIsCertificateBound` over a real mTLS listener: bound to the bootstrap certificate, a re-run does not move it, a named thumbprint binds that certificate, and the control token on another certificate of the same CA is `Unauthenticated`.
- Docs: core.md §3 row 5 and §4 (binding and certificate renewal), ADR-0006 §2, `setup-and-bootstrap.md`.
