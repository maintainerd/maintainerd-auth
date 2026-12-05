# HYG-005: Contributor entry points are broken — README build command fails on a fresh clone and the tracked Copilot instructions point at files and rules that do not exist

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs |
| Severity | Low |
| Confidence | Confirmed |
| Mode | Both |
| Component | `README.md`, `.github/copilot-instructions.md`, `CONTRIBUTING.md`, `internal/webui/assets_embed.go` |
| Standard | OpenSSF Baseline OSPS-DO (contributor documentation) |
| Found | Re-audit 2026-11-28 |

## Summary
A new contributor's first two steps fail or mislead: the README's "build the all-in-one binary" command does not compile on a clean checkout, and `.github/copilot-instructions.md` (tracked, read by every Copilot session) names the wrong Go module, tells agents to read a `PEBBLES.md`/`.pebbles/` spec graph that is not in the repo, and states rules the code openly breaks.

## Evidence
README build:
- `README.md:113` `go build -tags embedassets ./cmd/server`.
- `internal/webui/assets_embed.go:14-18` `//go:embed all:console` / `//go:embed all:identity`; both directories are gitignored (`.gitignore`: `/internal/webui/console/`, `/internal/webui/identity/`) and only filled by the Docker build (`Dockerfile:54-56`). `go:embed` with no matching files is a compile error.

Copilot instructions (`.github/copilot-instructions.md`):
- `:9` module `github.com/maintainerd/auth` — actual `go.mod:1` is `github.com/maintainerd/maintainerd-auth`.
- `:90-150` "Pebbles spec graph — required reading": `PEBBLES.md` and `.pebbles/` do not exist in the repo.
- `:11` "No `interface{}`" — 66 production uses (e.g. `internal/platform/cookie/cookie.go:140`). "No `panic` in library/service code" — `internal/oauth/routes.go:223-227` panics on purpose (documented). "No global mutable state" — see ARC-003.
- `:41` "Every exported … must have a Go doc comment" — 2,262 of 4,117 exported declarations have none (script over `internal/`, non-test, non-generated; worst: `internal/app` 265/275, `internal/user` 298/461, `internal/iam` 278/384).
- `:57` "No unused types, functions" — ARC-018 lists 75+.
- `CONTRIBUTING.md:21-23` also tells contributors to run `go build ./...`, `go test ./... -race` and `golangci-lint run` on the whole module; fine, but no doc mentions the embed step either.

## Impact / failure scenario
A first-time contributor copies the README command and gets `pattern all:console: no matching files found`. AI assistants following the tracked instructions waste time looking for a spec graph and enforce rules nobody else follows, producing churn.

## Root cause
The README was written for the Docker build; the Copilot file was copied from another project and never trimmed.

## Recommended fix
1. README: show `go build ./cmd/server` (API only, matches `internal/webui/assets_stub.go`), and the full embed build as the Dockerfile's three steps (`npm ci && npm run build` in each SPA, copy `dist` into `internal/webui/{console,identity}`, then `-tags embedassets`).
2. `.github/copilot-instructions.md`: fix the module path; delete the Pebbles block; replace the rules with a link to `docs/contributing/code-structure.md` (single source, per ARC-015), or delete the file.
3. Doc comments: enable `revive`'s `exported` rule for `internal/platform/**` first (mostly documented already) and ratchet — do not mass-generate comments that restate the name.
No runtime behaviour changes.

## Acceptance criteria
- [ ] The README build commands succeed on a clean clone.
- [ ] `.github/copilot-instructions.md` names no file that does not exist and no rule that contradicts code-structure.md.

## Tests to add
- CI: a job that runs the README build commands (or the Dockerfile build stage) on a clean checkout.
- The docs path-check proposed in ARC-015 also covers `.github/*.md`.

## Related
ARC-015 (contributing docs contradict each other; CLAUDE.md/AGENTS.md), ARC-016 (rules prose-only), ARC-018, ECO-032

## Fix 2026-11-28
- `README.md` "Building from source": `go build ./cmd/server` (API-only, `assets_stub.go`), plus the Dockerfile's steps for the embedded binary (`npm ci --ignore-scripts && npm run build` in each SPA, copy `dist` into `internal/webui/{console,identity}`, `go build -tags embedassets`). Verified `go build ./cmd/server` compiles on a clean clone.
- `.github/copilot-instructions.md` replaced by a short pointer: correct module path `github.com/maintainerd/maintainerd-auth`, links to `code-structure.md`, `testing.md`, `database-migrations.md`, `CONTRIBUTING.md`. The Pebbles block and the rules the code contradicts (no `interface{}`/`panic`/global state, every export documented, 100% coverage, `Test (scope)` commit format) are gone.
- Not done (recommendation 3 / tests): `revive` `exported` ratchet and a CI job that runs the README build — out of a docs fix's scope.
