# ECO-040: Auth's generated gRPC stubs live under `internal/` and the protos are not published as a versioned module, so every consumer must copy them by hand

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Tech debt |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `proto/maintainerd/auth/v1/*.proto` (`go_package`), `proto/buf.yaml`, `Makefile` |
| Standard | Go modules reference (internal packages); Buf Schema Registry / buf modules |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Core, and any platform service that wants the PDP over gRPC, needs auth's client stubs. The `go_package` of every proto points under `internal/`, which Go forbids other modules to import. No buf module or Go module is published. So core copies nine `.proto` files by hand, and they have already drifted (ECO-031). The contract in `docs/integration/core.md` cannot be consumed except by copying.

## Evidence
- `option go_package = "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth;authv1";` (`proto/maintainerd/auth/v1/authorization.proto:5`; the same in every file).
- `proto/buf.yaml` has no `name` (no BSR module). `Makefile:27-31` runs lint and breaking only.
- ECO-031 "Fix 2026-12-03" recorded drift in `api.proto` and `setup.proto`.

## Impact / failure scenario
Every consumer re-generates stubs from an unpinned copy. An additive change auth makes is invisible to core until someone re-copies, and a removed RPC fails only at runtime.

## Root cause
The stubs were generated for auth's own server only.

## Recommended fix
- Publish the protos: tag-pinned `proto/` consumed as a buf module (`buf.build/maintainerd/auth` or a git input `https://github.com/maintainerd/maintainerd-auth.git#tag=vX,subdir=proto`).
- Move the generated Go code to an importable path, for example a nested module `github.com/maintainerd/maintainerd-auth/api` (`api/gen/maintainerd/auth/v1`), versioned with auth's tags. Keep the server importing it from there.
- Update `docs/integration/core.md` §2 and §10 to name the module.

## Acceptance criteria
- [ ] A scratch module outside the workspace can `go get` the stubs at a tag and build a `SetupServiceClient`.
- [ ] Core's drift check (ECO-031) compares against the published module.

## Tests to add
- A CI job: `go mod init x && go get <stub module>@<tag> && go build` (the same smoke ECO-023 asks for the SDK).

## Related
ECO-031, ECO-023, TST-021 case 1. Contract: `docs/integration/core.md` §2, §10.
