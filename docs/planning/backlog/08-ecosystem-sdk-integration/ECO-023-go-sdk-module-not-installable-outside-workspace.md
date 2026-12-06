# ECO-023: The Go SDK cannot be installed by anyone outside the local workspace: the module path does not match the repository, it depends on a sibling through a local `replace`, and it ships no LICENSE

| Field | Value |
|---|---|
| Status | 🟨 Partial — owner action: module path (touches core, agent and secret); core side deferred until core is built (ADR-0006) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (static go.mod semantics; runtime check in a clean module: `go get github.com/maintainerd/sdk@latest`, expected to fail resolving the module and/or `github.com/maintainerd/secret@v0.0.0-00010101000000-000000000000`) |
| Mode | Both |
| Component | maintainerd-sdk `go.mod`, repository root |
| Standard | Go modules reference (module path ↔ VCS path; `replace` applies only in the main module) |

## Summary
The Go SDK is positioned as "the one library external apps … import" (`plan/08-sdk.md`: "a `go get github.com/maintainerd/sdk` pulls the client and nothing else"). But:
1. Its module path is `github.com/maintainerd/sdk` while the repository is `github.com/maintainerd/maintainerd-sdk`. Without a vanity-import redirect, `go get` resolves a non-existent repo.
2. It requires `github.com/maintainerd/secret v0.0.0-00010101000000-000000000000`, satisfied only by `replace … => ../maintainerd-secret`. Go ignores `replace` in dependencies, so every consumer fails to resolve that zero pseudo-version, and `maintainerd-secret`'s own module path also differs from its repo.
3. No LICENSE file is tracked, so legally it cannot be adopted.
Every in-repo consumer (core, agent, secret) works only because each one re-declares the same local `replace` directives.

## Evidence
`maintainerd-sdk/go.mod:1,8,22`:
```
module github.com/maintainerd/sdk
	github.com/maintainerd/secret v0.0.0-00010101000000-000000000000
replace github.com/maintainerd/secret => ../maintainerd-secret
```
`git -C maintainerd-sdk remote -v` gives `https://github.com/maintainerd/maintainerd-sdk`. `maintainerd-secret/go.mod:1` is `module github.com/maintainerd/secret` (remote `maintainerd-secret`).

`maintainerd/go.mod:130-134`. Consumers patch around it:
```
replace github.com/maintainerd/sdk => ../maintainerd-sdk
replace github.com/maintainerd/secret => ../maintainerd-secret
```
`git -C maintainerd-sdk ls-files | grep -ci license` gives `0`.

## Impact / failure scenario
An external Go developer cannot `go get` the SDK, so they cannot use the verifier, `authz` PEP, or credentials the docs point them to. They fall back to hand-rolled verification without the SDK's fail-closed `authz.Resolve`. The JS SDK, by contrast, is published with provenance.

## Root cause
The SDK has only been consumed inside the multi-repo workspace through local `replace` directives. The publishing path was never exercised.

## Recommended fix
- Either rename the module to `github.com/maintainerd/maintainerd-sdk` (and the same for secret, kit, and core) or host vanity import metadata at `maintainerd.dev` / `github.com/maintainerd/sdk` redirect pages.
- Remove the dependency on the secret **server** module: generate the secret gRPC client stubs into the SDK (or a small `maintainerd-proto` module) and tag real versions.
- Add LICENSE (Apache-2.0 to match the other repos) and a CI job that runs `GOFLAGS=-mod=mod go list -m all` from a scratch module importing the tagged SDK.

## Acceptance criteria
- [ ] From an empty module, `go get <sdk path>@vX.Y.Z` and `go build` succeed with no `replace`.
- [ ] A LICENSE file is present.

## Tests to add
- A CI "consumer smoke" job: a scratch module that imports `auth`, `authz`, and `credentials` at the release tag.

## Related
ECO-027 (contract tests).

## Fix 2026-12-02
- `LICENSE` added (Apache-2.0, the same text as maintainerd-auth).
- The dependency on the secret server module is gone: the generated SecretService stubs are copied into `secret/internal/secretv1` (from `maintainerd-secret/gen/maintainerd/secret/v1`), and `go.mod` drops the `github.com/maintainerd/secret` require and its local `replace`. The SDK now builds with no `replace` at all. No workspace binary links both copies (secret imports only `sdk/authz`; agent and core never import secret's `gen`), so there is no duplicate proto registration.
- Tests: none new (build-only change); `go build ./...` and `go test ./...` pass with `GOPROXY=off` and no replace.
- Left open: the module path (`github.com/maintainerd/sdk` vs the `maintainerd-sdk` repo). Renaming it, or serving vanity-import metadata, changes the import path in core, agent and secret, which are outside this pass. The consumer smoke CI job also waits on that.

## Fix 2026-12-03
**Owner action**: the module path `github.com/maintainerd/sdk` does not match the repository `github.com/maintainerd/maintainerd-sdk`. Not changed here: renaming it changes every import in core, agent and secret, and breaks their `replace` lines. Core holds uncommitted work. Pick one:
- **Rename the GitHub repo to `maintainerd/sdk`** (smallest: no code change; GitHub redirects the old URL). Then tag `v0.1.0`, and `go get github.com/maintainerd/sdk@v0.1.0` resolves.
- Or change `go.mod` to `module github.com/maintainerd/maintainerd-sdk`, then run `gofmt -r`/`sed` over the imports in maintainerd, maintainerd-agent and maintainerd-secret, and update their `replace` lines, in one change per repo.
After either, add the consumer smoke job (`go mod init x && go get <module>@<tag> && go build`). `docs/integration.md` §8 states the current limit.

## Update 2026-12-06 (ADR-0006)
- The module-path decision is still the owner's. Core's import of the SDK is deferred until core is built; [`docs/integration/core.md`](../../../integration/core.md) §11 names the SDK calls core uses and states this limit.
- Related new gaps: ECO-040 (auth's own gRPC stubs are under `internal/` and unpublished) and ECO-041 (no PDP or control-plane client in either SDK).
