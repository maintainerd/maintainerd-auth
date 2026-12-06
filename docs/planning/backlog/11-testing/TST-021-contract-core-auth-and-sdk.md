# TST-021: No contract tests between core and auth (the proto copies have drifted) or between the SDKs and the server

| Field | Value |
|---|---|
| Status | 🟨 Partial (auth halves of cases 2, 3, 9 done; SDK cases 5–8 done in the SDK repositories' CI; core-side cases 1, 3, 4 deferred until core is built, see ADR-0006) |
| Type | Test gap · CI gate |
| Severity | Medium |
| Tier | Contract |
| Component | `maintainerd-auth/proto`, `maintainerd/proto/maintainerd/auth/v1` (core copy), `maintainerd/internal/authctrl`, `maintainerd/internal/setup`, `maintainerd/internal/platform/authz`, `maintainerd-sdk/auth` (verifier, discovery, tokensource), `maintainerd-sdk-javascript` |

## Summary
In ecosystem-attached (controlled) mode, core provisions auth over gRPC (`SetupService`, `TenantService`, `ClientService`, `PolicyService`) and validates auth-issued tokens with the Go SDK. Every core test uses fakes:
- `fakeAuth` (`maintainerd/internal/authctrl/applier_test.go:16-216`);
- `fakeStewardSetupClient`;
- `staticVerify` (`maintainerd/internal/platform/authz/authz_test.go:14`).

Core keeps a **hand-synced copy** of the auth protos, and that copy has drifted: 10 shared files differ (`diff -rq`), per the sub-agent inventory.

The Go SDK's `auth/verifier.go`, which every downstream service uses to validate auth's JWTs, has **no tests at all**. It accepts RS256 and ES256, and checks `iss`/`aud` only when non-empty (`verifier.go:49-55`, per inventory). An `iss`/`aud`/`exp` regression there, or a claim rename on the server, would break or weaken every consumer silently.

## Current state
- auth: `buf lint` + `buf breaking` against `origin/main` (`Makefile:27-31`, `ci.yml` proto job). The in-repo gRPC contract is deep (`internal/server/grpc_contract_test.go` "fully served", `grpc_control_policy_coverage_test.go`).
- core: `go test -race` + `buf lint`, but no `buf breaking` and no drift check against auth.
- `maintainerd-sdk`: 4 test files; `auth/verifier.go`, `discovery.go` and `tokensource.go` are untested; **no CI** (no `.github/`).
- `maintainerd-sdk-javascript`: deep negatives with mocked `fetch`; CI only on tag `v*` (`publish.yml`); coverage thresholds never enforced.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Proto drift check in core CI: `buf breaking` of core's copy against `maintainerd-auth/proto` at the pinned auth version, **or** consume auth's protos as a buf module / Go module instead of copying | no un-synced diff | ⬜ Todo |
| 2 | SetupService contract: core's `setup` provisioning sequence against an **in-process real auth gRPC server** (bufconn via `internal/server/grpctest` plus the integration DB) | tenant, admin, control client and control policy are created; a second run is idempotent; after `CompleteSetup`, provisioning calls are refused | ⬜ Todo |
| 3 | Control-plane authz contract: core's service principal can call exactly the RPCs `seeder.DefaultControlActions` grants (shared with `TestControlPolicyCoversEveryCoreProvisioningMethod`) and nothing else | — | 🟨 Partial (auth side only) |
| 4 | `on_behalf_of` contract: core signs the actor claim the way auth verifies it (`grpc_onbehalfof_test.go`) | a real signed round-trip | ⬜ Todo |
| 5 | Go SDK verifier unit tests: tampered signature, `alg=none`, HS256 confusion, wrong `iss`, wrong `aud`, expired, unknown `kid` → JWKS refresh, JWKS fetch failure, ID token presented as access JWT | rejected each; the empty-`iss`/`aud` config **fails closed** (decide and pin) | ⬜ Todo |
| 6 | Go SDK against the live e2e issuer (TST-014 stack): discovery → verify a real access JWT, introspect, userinfo, `client_credentials` and `private_key_jwt` token sources | success; claims mapping matches the server's | ⬜ Todo |
| 7 | JS SDK against the live e2e issuer: PKCE flow, refresh, verify, logout (shared with TST-015) | — | ⬜ Todo |
| 8 | CI: `maintainerd-sdk` gets a workflow (`go test -race ./...`); JS SDK runs `test:cov` on PRs and enforces its 100/75 thresholds | — | ⬜ Todo |
| 9 | mTLS cert binding contract: core's client certificate thumbprint is bound to its client, and a different cert is refused over a **real TLS listener** (auth side: `grpc_cert_binding_test.go` uses peer injection) | — | ⬜ Todo |

## Harness / tooling needed
- A buf module published from `maintainerd-auth/proto` (or a `go.work` workspace in CI).
- A cross-repo CI job in core that checks out auth at the pinned ref and runs the bufconn contract suite.
- The TST-014 stack for the SDK live tests.

## Done when
- [ ] Core cannot merge a proto that diverges from auth's
- [ ] The SetupService contract suite runs in core CI against real auth code
- [ ] The Go SDK verifier is ≥ 95 % covered and both SDKs run tests on every PR

## Related
SECURITY-TEST-MATRIX rows 38–40; TST-014, TST-015.

## Fix 2026-11-28 (sweep 3)
Not started: every case is in other repositories (core, maintainerd-sdk, maintainerd-sdk-javascript) or needs their CI, which is outside this worktree. The real e2e stack (TST-014) is the target the SDK live tests (cases 6–7) can now run against.

## Fix 2026-12-03
Not advanced: cases 1 and 3–8 live in other repositories (core, maintainerd-sdk, maintainerd-sdk-javascript) and their CI. The auth-side halves that can live here are case 2 (SetupService contract over bufconn with the integration DB) and case 9 (mTLS binding over a real TLS listener); plan to add them under `tests/integration` with `internal/server/grpctest`.

## Fix 2026-12-05
Auth-side halves, `tests/integration/grpc_contract_test.go` (the gRPC seam `server.NewTestGRPCServer`, integration/e2e tags only, now takes server options):
- Case 2: `TestSetupService_ContractOverGRPC`. A fresh database and a second `app.App`, served over gRPC with `SETUP_BOOTSTRAP_TOKEN` set, driven in core's order (`internal/setup/orchestrator.go` in core): no token or a wrong one → Unauthenticated and no tenant; `GetSetupStatus` → `CreateTenant` → `RegisterControlService` (control policy attached) → `EnsureControlClient` with a JWKS (`private_key_jwt`, the JWKS stored) → `CreateAdmin` last. A re-run of `RegisterControlService` / `EnsureControlClient` reports `already_existed` with the same ids and creates no second service. After `CreateAdmin` activates the system tenant, `CreateTenant`, `CreateAdmin`, `RegisterControlService` and `EnsureControlClient` are all refused and the tenant, service, client and user counts do not move.
- Case 9: `TestGRPCCertBinding_RealTLSListener`. The gRPC surface on a real TCP listener with `RequireAndVerifyClientCert` and a throwaway CA; a client whose `config.mtls_bound_cert_thumbprint` (set through the REST API) is one leaf's RFC 8705 thumbprint: that leaf → `ListRoles` OK; another leaf of the same CA → Unauthenticated "bound to a different client certificate"; a leaf of another CA → the handshake fails (Unavailable) before any RPC.
- Case 3 (auth side) was already covered (`TestControlPolicyCoversEveryCoreProvisioningMethod`).

Left, and why: case 1 (proto drift check in core CI), 3 (core half), 4 (core signing the actor claim; auth's verification of `act` is pinned by `grpc_delegation_test.go` and exercised by the TST-013/TST-018 gRPC tests), 5–6 (Go SDK verifier and live SDK tests in maintainerd-sdk), 7 (JS SDK), 8 (SDK CI). All are in other repositories, which this pass may not touch.

No bugs found.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestSetupService_ContractOverGRPC|TestGRPCCertBinding_RealTLSListener' ./tests/integration/`

**DB:** none

## Fix 2026-12-06
- Cases 5–8 (Go SDK verifier and live SDK tests, JS SDK, SDK CI) are done: both SDKs run their contract suites against a seeded live auth on every PR and nightly (ECO-027; maintainerd-sdk 9a9feb40, maintainerd-sdk-javascript 660252ca).
- Cases 1 (proto drift check in core CI), 3 (core half) and 4 (core signing the actor claim) live in maintainerd core, which is not built yet. They are deferred until core development starts and will be written against the core control-plane contract (ADR-0006, `docs/integration/core.md`).

## Update 2026-12-06 (ADR-0006)
- **Deferred**: cases 1, 3 (core half) and 4 need core, which is not built yet. Cases 5-8 are done in the SDK repositories (see the Fix above).
- The contract those cases test is now written down: [`docs/integration/core.md`](../../../integration/core.md) and [ADR-0006](../../../adr/0006-standalone-and-ecosystem-modes.md) §2.
- **New auth-side follow-up:** TST-029 pins the contract itself (each use case with its minimum grant, everything else denied), so core's side can reuse the same matrix.
