# ECO-040: Auth's generated gRPC stubs live under `internal/` and the protos are not published as a versioned module, so every consumer must copy them by hand

| Field | Value |
|---|---|
| Status | 🟨 Partial — auth side done; owner action: cut the first `api/vX.Y.Z` tag with the next release; core half (drift check against the module) deferred until core is built (ADR-0006) |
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

## Fix 2026-12-07
- **Importable Go module.** The stubs moved from `internal/platform/gen/go/maintainerd/auth` to the nested module `github.com/maintainerd/maintainerd-auth/api` (`api/go.mod`, package `api/gen/maintainerd/auth/v1`, still `authv1`). It requires only `google.golang.org/grpc` and `google.golang.org/protobuf`, so a consumer does not pull auth's server dependencies. Auth imports it through `require … v0.0.0-00010101000000-000000000000` plus `replace … => ./api` in `go.mod`; `Dockerfile` and `Dockerfile.local` copy `api/go.mod` and `api/go.sum` before `go mod download`. The 50 importing files changed only their import line.
- **Protos.** Every `option go_package` now names the published path. `proto/buf.gen.yaml` generates into `../api` with `module=github.com/maintainerd/maintainerd-auth/api`. `proto/buf.yaml` excepts `FILE_SAME_GO_PACKAGE` from `buf breaking` (the Go import path is not the wire or JSON contract), and `tests/arch/proto_go_package_test.go` `TestProtoGoPackageIsPublished` pins every file's `go_package` to the published value instead. `make proto-breaking` passes against `origin/main`.
- **buf module.** Published by git input, `https://github.com/maintainerd/maintainerd-auth.git#tag=vX.Y.Z,subdir=proto`. No BSR name is claimed: `buf.build/maintainerd/auth` does not exist and needs an owner to create it.
- **Versioning.** `.github/workflows/release.yml` job `tag-api-module` tags `api/<tag>` on each `v*` release. It never moves an existing `api/` tag (the Go checksum database pins versions), so the moving `v0.1.0` pre-release cannot publish stubs; the first module version is the next new tag.
- **CI.** The Proto job installs pinned plugins (`make proto-tools`: buf v1.59.0, protoc-gen-go v1.36.12, protoc-gen-go-grpc v1.6.2), fails on stub drift (`make proto-check`, which also vets the module) and runs `make api-smoke` (`scripts/api-smoke.sh`): a scratch module outside the repo builds a `SetupServiceClient` and an `AuthorizationServiceClient`. `scripts/api-smoke.sh api/vX.Y.Z` runs the same smoke against a pushed tag. Regenerating with the pinned plugins also refreshed stubs that an older protoc-gen-go-grpc (v1.5.1) had produced. The coverage grep for the old path is gone (the module is outside `go test ./...`); gosec walks directories, so its `-exclude-dir` now names `api/gen`.
- **Docs.** `docs/integration/core.md` §2, §10 and §11, `docs/features/grpc.md`, `docs/contributing/architecture.md`, `docs/contributing/testing.md`, `codecov.yml`, `CHANGELOG.md`.
- **Left open.** Acceptance criterion 1 at a tag needs the first `api/vX.Y.Z` (owner action, next release); until then the SDKs pin a pseudo-version of this branch. Criterion 2 (core's drift check) is core's half, deferred until core is built.
