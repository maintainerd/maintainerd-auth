# ECO-031: Core re-implements the policy-enforcement point and auth credentials in three private copies instead of using the shared SDK, and vendors auth's protos with no drift check

| Field | Value |
|---|---|
| Status | 🟨 Partial — SDK credential knobs done; core half (proto drift check, guards, token source) deferred until core is built (ADR-0006) |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | maintainerd `internal/platform/authz/authz.go`, `internal/grpcserver/interceptor.go`, `internal/grpcserver/server.go`, `internal/authctrl/token.go`, `proto/maintainerd/auth/v1/*.proto`, `Makefile` |
| Standard | — |

## Summary
The platform rule (`plan/08-sdk.md`, SDK README) is "verify in the sdk, enforce in the kit/sdk authz, written once so every service guards identically". Core instead has:
1. Its own HTTP `Claims` + `SDKVerifyForService` + permission matcher (`internal/platform/authz`).
2. A second copy for gRPC (`internal/grpcserver/interceptor.go` + `server.go`).
3. Its own `private_key_jwt` token source (`internal/authctrl/token.go`), justified as "the SDK's are unexported".
None of the three has the SDK `authz` features (actor-kind enforcement, MRN scoping, blanket actions). A fix made in one copy does not reach the others: the `client_id` fix (ECO-004) landed only in core, and the scope-as-permission union (ECO-019) exists in all three. Separately, core hand-copies nine auth `.proto` files ("copy the upstream file verbatim"). `buf breaking` runs only against core's own history, so an incompatible change in auth's proto would not be detected. The copies are in sync today, differing only in comments and `go_package`.

## Evidence
- `maintainerd/internal/platform/authz/authz.go:23-30,44-66,80-110` (Claims, matcher, SDK adapter #1).
- `maintainerd/internal/grpcserver/interceptor.go:18,122` and `server.go:77` (Claims, matcher, SDK adapter #2).
- `maintainerd/internal/authctrl/token.go:27-33`: "a small local implementation rather than the SDK's PrivateKeyJWT …".
- `maintainerd/proto/maintainerd/auth/v1/api.proto:9-16` header: "Kept in sync with maintainerd-auth/proto/… — copy the upstream file verbatim". `Makefile:5`: `PROTO_BREAKING_AGAINST ?= ../.git#branch=origin/main,subdir=proto` (core's own history, not auth's).
- A diff of the nine shared files shows only comment and `go_package` differences (verified in this audit).

## Impact / failure scenario
Security fixes diverge across copies. Core cannot adopt `Actor`/MRN enforcement without a rewrite. A future auth proto field rename compiles in both repos and fails at runtime.

## Root cause
The SDK's authz package arrived after core's guards were written, and the SDK credentials lacked hooks (skew, redaction, testability) that core needed.

## Recommended fix
- Migrate core HTTP and gRPC guards to `sdk/authz.Guard` with a core `Map`. Delete both private matchers.
- Add the missing knobs to the SDK credential (configurable refresh skew, redacted errors, an exported assertion builder for tests) and switch `authctrl` to it.
- Publish auth's protos as a versioned module (e.g. `maintainerd-proto`) consumed by core, or add CI that diffs core's vendored files against auth's (ignoring `go_package`) and runs `buf breaking --against` auth's repo.

## Acceptance criteria
- [ ] Core has exactly one token-verification/permission path, and it comes from the SDK.
- [ ] CI fails when vendored auth protos drift.

## Tests to add
- The existing core authz tests ported onto the SDK guard; a proto drift check job.

## Related
ECO-004, ECO-019.

## Fix 2026-12-03
- maintainerd-sdk dfba541 `fix(credentials): configurable refresh skew; token errors name the status`. `ClientCredentialsConfig` and `PrivateKeyJWTConfig` gain `RefreshSkew` (default `DefaultRefreshSkew` = 30s). `postToken` reports a non-200 status before it decodes (an edge 502 used to read "decode token response"), reads at most 1 MiB, and quotes only auth's OAuth error or the status. That matches the redaction rule in core's `authctrl/token.go`. Tests: `TestRefreshSkewIsConfigurable` and `TestTokenErrorNamesStatusForNonJSONBody`; both failed before the fix. Core builds against it.
- Not added: an exported assertion builder. A test can decode the assertion from the posted form instead, as `TestPrivateKeyJWTSendsClientID` does.
- **Proto drift found (2026-12-03)**, comments and `go_package` ignored: `api.proto` lacks `CreateAPIRequest.identifier = 8` (blocks ECO-006). `setup.proto` still declares `CreateProfile` / `CreateProfileRequest` / `CreateProfileResponse`, which auth has removed (core does not call it). The other seven files match.
- **Owner actions (core)**: (1) re-vendor `api.proto` and `setup.proto`, then `make proto`; (2) add a drift check in `Makefile` and CI: `buf breaking proto --against '../maintainerd-auth/.git#branch=main,subdir=proto'`, or a `diff` of the nine files with comments and `go_package` removed; (3) replace `authctrl/token.go`'s `tokenSource` with `sdk.PrivateKeyJWT(sdk.PrivateKeyJWTConfig{…, RefreshSkew: cfg.RefreshSkew})`; (4) move the HTTP and gRPC guards to `sdk/authz.Guard` and delete both private matchers (this also closes ECO-019).

## Update 2026-12-06 (ADR-0006)
- **Deferred**: every open item is in core, which is not built yet. The proto contract core pins to is [`docs/integration/core.md`](../../../integration/core.md) §2 and §10 (one `v1` package, additive only, `buf breaking` on every PR; core pins an auth tag and runs a drift check).
- **New auth-side gap:** ECO-040. Auth publishes no proto module and its stubs are unimportable, which is the root of the hand copy. Fixing it removes the need for a diff-based drift check.
