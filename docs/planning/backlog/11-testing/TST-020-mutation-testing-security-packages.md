# TST-020: No mutation testing; coverage % hides that 15 of 25 sampled security guards can be deleted without a failing test

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | CI gate · Test quality |
| Severity | Medium |
| Tier | Mutation |
| Component | `internal/platform/jwt`, `internal/platform/middleware`, `internal/platform/dpop`, `internal/platform/crypto`, `internal/oauth`, `internal/authn`, `internal/mfa`, `internal/idp`, `internal/federation`, `internal/iam`, `internal/client`, `internal/webhook`, `internal/server` |

## Summary
`internal/oauth` is 77 % covered. Yet deleting the refresh-reuse family revocation, the code-replay revocation, or the PKCE-downgrade guard fails nothing (TST-002). Coverage measures execution, not assertion.

Mutation testing makes "would a test fail if this guard were removed?" a mechanical CI metric instead of a manual audit. The manual audit in SECURITY-TEST-MATRIX found 15 uncaught guards out of 25 sampled.

## Current state
- No mutation tool is configured (no `gremlins`, `go-mutesting` or `ooze` in the repo or CI).
- The manual guard check is in SECURITY-TEST-MATRIX §"Guard mutation check".

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Baseline `gremlins unleash` on each security package (above) | report killed/lived/not-covered per package, committed as `docs/testing/mutation-baseline.md` | ✅ Done |
| 2 | Curated "security guard" mutants, re-run nightly: each row of the guard mutation table, expressed as a gremlins mutant or a hand-written patch | every guard mutant is **killed** | ✅ Done |
| 3 | Efficacy gate per security package: killed / (killed + lived) ≥ current baseline, ratcheting to ≥ 85 % | nightly job fails on regression | ✅ Done |
| 4 | Operators enabled: conditionals-negation, conditionals-boundary, increment-decrement, invert-negatives, arithmetic-base, invert-logical, remove-self-assignments | config committed | ✅ Done |
| 5 | Diff-scoped run on PRs touching security packages (`--diff origin/main`), advisory comment only | — | ✅ Done |
| 6 | Surviving mutants are triaged: each gets a test or a documented equivalent-mutant waiver | waiver file reviewed by security CODEOWNERS | ✅ Done |

## Harness / tooling needed
- `github.com/go-gremlins/gremlins`, `.gremlins.yaml` per package group, and a nightly CI job (it can take 30–60 min with `-p`).
- Optional: a hand-rolled mutation runner for the curated guard patches (`git apply` → `go test ./pkg` → expect failure) for exact control of case 2.

## Done when
- [x] The nightly mutation job exists with the per-package efficacy gate
- [x] Every curated guard mutant is killed
- [x] The baseline and trend are published

## Related
SECURITY-TEST-MATRIX guard table; TST-001 to TST-010.

## Fix 2026-11-28 (sweep 3)
Case 2 (curated guards): `scripts/mutation_guards.py` (`make mutation`, nightly job `mutation-guards`). Each of 12 mutants rewrites one exact guard snippet in a copy and runs the owning package with `go test -overlay`; the run fails if any survives or a snippet is stale. Guards: M08 PKCE downgrade, M12 refresh family revocation, RSA-PSS PS256-only, issuer allow-list, M13 step-up freshness, CSRF comparison, M30 first-party `aud`, M14 first-party gate mount, DPoP jti replay, M15 reset-link tenant, M16 upstream nonce, M40 workload client tenant. Local run: all 12 KILLED.

Left open: cases 1, 3, 4, 5, 6 (gremlins baseline, efficacy gate, operator config, diff-scoped PR runs, waiver file). gremlins was not added: its install could not be verified at a pinned version here.

## Fix 2026-12-03
Not advanced. Every remaining case depends on a mutation engine (gremlins or go-mutesting) installed at a pinned version, which cannot be downloaded and verified here. The curated `-overlay` guard mutants (case 2) keep running nightly. Plan: pin `gremlins` by version and checksum in the nightly job, record a per-package baseline, then add the efficacy gate, operator config, diff-scoped PR runs and the waiver file.

## Fix 2026-12-05
gremlins could not be installed at a pinned, verified version here, so the engine is in-repo: `scripts/mutate` (Go, standard library). It tokenises each non-test file with `go/scanner` (comments and strings are never mutated), applies one operator change at a time and runs the package's tests with `go test -overlay` (the tree is never edited), like the curated runner. Verdicts KILLED / LIVED / NOT COVERED (no test executes the line, from one `-coverprofile` run; not run) / NOT VIABLE (does not compile) / TIMED OUT (3× the clean run, min 60 s; counted as killed). Unit tests `scripts/mutate/main_test.go` (no comment or string is touched; efficacy and waivers).
- Case 4 (operators): conditionals-negation, conditionals-boundary, increment-decrement, invert-negatives (unary minus dropped), arithmetic-base, invert-logical, remove-self-assignments, all on by default (the operator table in `main.go` is the committed config).
- Case 1 (baseline): `docs/testing/mutation-baseline.md`, written by `-write`. `./internal/platform/dpop` 48 killed / 0 lived / 2 waived, `./internal/platform/crypto` 45 / 0 / 1: 100 % each after triage. The run took ~5 min for both on this laptop; the larger packages (oauth, authn, middleware) are hour-scale, which this machine must not run.
- Case 6 (triage): every survivor got a test or a waiver. Tests: `dpop` "iat within the future skew is accepted" (killed `-30*time.Second` → `-30/time.Second`); `crypto` `TestAtRest_MutationSurvivors` (two retired keys, the "no encryption key configured" error, an empty key id is not an envelope). Waivers in `scripts/mutation-waivers.txt` (`file:line:operator  # reason`), each an equivalent mutant: the DPoP age bounds (a nanosecond wall-clock difference is never exactly the bound) and the GCM short-ciphertext bound (a nonce-only value fails `gcm.Open` anyway).
- Case 3 (gate): nightly `mutation-operators` job, one matrix entry per security package, runs `go run ./scripts/mutate -gate docs/testing/mutation-baseline.md <pkg>`; a baselined package whose efficacy drops fails it. `make mutation-operators PKGS=…` runs the same locally. The slow packages are sharded (`-shard i/n`, `-json`, `-aggregate`) and gated by a final `mutation-gate` job: see `docs/testing/mutation-nightly.md`.
- Case 5 (PR): `ci.yml` `mutation-diff` (pull requests only, `continue-on-error`, not in `ci-gate`): `-diff origin/$GITHUB_BASE_REF` mutates only the changed lines of the security packages and writes the result to the job summary. Packages with no changed lines skip even the coverage run.
- Case 2 maintenance: the curated guard runner (`make mutation`) had four stale snippets (M12, M13, M15, M16: code moved or changed signature), so the nightly guard job was failing on "STALE". Refreshed; all four KILLED.

Not verified: the nightly and PR jobs were not run in GitHub Actions (YAML parses; the commands are the ones run locally).

**Tests:** `go run ./scripts/mutate -write docs/testing/mutation-baseline.md ./internal/platform/dpop ./internal/platform/crypto`; `python3 scripts/mutation_guards.py M12 M13 M15 M16`; unit `./scripts/mutate ./internal/platform/dpop ./internal/platform/crypto ./tests/arch`.

**DB:** none

## Fix 2026-12-18

`Mutation (./internal/mfa)` failed every night since 2026-12-12, each time with `The runner has received a shutdown signal` (exit 143) after 19 to 60 minutes, not with a `GATE` line. `docs/testing/mutation-baseline.md` has no `./internal/mfa` row, so the gate cannot fail on score. The job's own command, run locally, finished with exit 0: killed 360, lived 59, not covered 233, not viable 169, efficacy 85.9%.

Likely cause, not reproduced: `runMutant` killed only `go test` when a mutant hung, so the test binary kept running and the runner was starved. Now `go test -timeout` stops the binary itself, the verdict is `TIMED OUT` (counted as killed), and a unit test pins it (`TestRunMutantTimesOutAHungTest`).

No threshold was lowered and no row added. The first nightly after merge confirms the fix; if mfa still dies the cause is something else on the runner.

## Fix 2026-12-18 (2)

`Mutation (./internal/mfa)` still died with `The runner has received a shutdown signal` after the first fix (which only stopped hung test binaries). Measured here by running the job's own command (`go run ./scripts/mutate ./internal/mfa`) with a sampler (peak of the whole machine's resident memory, and `du` of the Go build cache plus `/tmp`; `/usr/bin/time` is not installed):

| | Before | After |
|---|---|---|
| Peak resident memory (whole machine, about 0.4 GB idle) | 14.1 GB; the kernel OOM-killed a process during the run | 1.2 GB |
| Peak disk (`GOCACHE` + `/tmp`) | 4.7 GB (cache 0.74 GB at start, 4.6 GB at end, about 6 MB per mutant, never trimmed) | 1.35 GB (real cache 0.65 GB, flat) |
| Verdicts | killed 360, lived 59, not covered 233, not viable 169, 85.9% | identical |

Two causes, both in `scripts/mutate`:

1. **Unbounded memory.** `-timeout` bounds a mutant's time, not its memory; a mutant that allocates without end reaches the runner's 7 GB before the timeout. `runMutant` now runs `go test` in its own process group and kills the group when its resident memory passes 2 GiB (`maxMutantRSS`, read from `/proc`; Linux only, other systems keep the timeout). The verdict is `TIMED OUT`, counted as killed like a hang. The same group kill replaces the old kill of `go test` alone on the backstop.
2. **A build cache that grows per mutant.** Every mutant compiles a new variant of the package, and Go keeps each in `GOCACHE`. The mutants now run against a throwaway hard-link clone of the warm cache (`mutantCache`, re-cloned every 40 mutants, removed on exit), so the real cache stays flat. If hard links are unavailable the shared cache is used as before. Each mutant's temp files are also removed when it finishes.

`fail-fast: false` was already on the matrix. No threshold, timeout or baseline row changed. Tests: `TestCloneCacheIsolatesNewEntries`, `TestTreeRSSAndStopTree`. Not verified: a run in GitHub Actions; the memory cap firing on a real runaway mutant (none was isolated, so which mutant exceeded the memory is unknown).

## Fix 2026-12-25
The nightly run 51565224701 finished jwt (88.5 %), mfa (86.0 %), federation (86.0 %) and webhook (90.0 %) for the first time, so each has a row in `docs/testing/mutation-baseline.md` and the gate now fails when one drops. Eight of that run's sixteen oauth shards were cancelled at their time limit; `ci(mutation): run only the tests that execute a mutant's line` landed on `main` after it. authn has no row until a nightly finishes with its gate job reached.

Nightly 51771583168 (2026-12-25) finished every shard and its gate: authn measures 78.5 % (963 killed, 264 lived), and has its row.

## Fix 2026-12-26
Case 6: `.github/CODEOWNERS` names an owner for the waiver file, the mutation baseline, the route authorization table (TST-008 case 10), the lint and architecture allow-lists and the workflows. GitHub asks that owner for a review. "Require review from Code Owners" stays off: with one maintainer nobody could approve the maintainer's own pull request. Turn it on when there is a second one.
