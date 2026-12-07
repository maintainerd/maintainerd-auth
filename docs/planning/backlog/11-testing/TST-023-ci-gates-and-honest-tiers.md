# TST-023: CI does not run integration or e2e, has no per-package coverage gate, and Codecov ignores the router authz wiring

| Field | Value |
|---|---|
| Status | 🟨 Partial (branch protection, an owner action) |
| Type | CI gate |
| Severity | Medium |
| Tier | Unit · Integration · E2E (pipeline) |
| Component | `.github/workflows/ci.yml`, `codecov.yml`, `Makefile`, `docs/contributing/testing.md`, `CLAUDE.md`, `docs/planning/test-coverage.md` (missing) |

## Summary
The test suite's signal is weaker than it looks:
- CI runs only the untagged unit tier.
- The coverage floor is a single **total** of 68 %, while the docs promise "≥80% per domain package is the CI floor".
- Codecov's ignore list removes `internal/server` and `internal/app`, which hold the router's authz composition and the gRPC permission map.
- The coverage plan that `CLAUDE.md` tells contributors to maintain does not exist.

A security-package regression from 95 % to 60 % passes CI as long as the total stays above 68 %.

## Current state
- `ci.yml` test job runs `go test ./... -count=1 -race -coverprofile=coverage.out -covermode=atomic -timeout=600s`. No `-tags integration` or `-tags e2e`. `continue-on-error: true` is set, then "Fail if tests failed" (fine).
- `ci.yml` "Enforce coverage floor": `COVERAGE_MIN: "68"`, total only, `internal/platform/gen/` excluded.
- `codecov.yml` `ignore`: `cmd/server`, `internal/app`, `internal/server`, `internal/platform/database`, `internal/platform/runner`, `internal/platform/gen`, `internal/platform/model`, `internal/setup/seeder`. Target is `auto` with 1 % threshold.
- `docs/contributing/testing.md:46` says "≥80% per domain package is the CI floor". `:1046` says "There is no hard percentage gate". `CLAUDE.md:69` says "Target ≥80% per domain package. Track gaps in docs/planning/test-coverage.md", but `docs/planning/` does not exist.
- `Makefile`: no `test-integration`, `test-e2e` or `fuzz` targets.
- The frontend jobs do not upload coverage; the SDK repos have no PR CI (TST-021).
- `-race` is on (good). `-shuffle` is off.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Add `.testcoverage.yml` (`vladopajic/go-test-coverage`) with per-package floors at the **current** values (COVERAGE-MATRIX) and targets 95/85; fail the PR on any drop | a PR lowering `internal/oauth` coverage fails | ⬜ Todo |
| 2 | Remove `internal/server` (and the logic-bearing `internal/app/adapters_*`) from `codecov.yml` `ignore`; keep only generated and DB-driver code ignored | the Codecov project % includes the router | ⬜ Todo |
| 3 | Add CI job `integration` (TST-011) and job `e2e` (TST-014) as required checks | — | ⬜ Todo |
| 4 | Add `-shuffle=on` to the unit job; re-run failures once and report flakes | — | ⬜ Todo |
| 5 | Makefile targets: `test-integration`, `test-e2e`, `fuzz-smoke`, `mutation`, `conformance` | documented in `testing.md` "Running Tests" | ⬜ Todo |
| 6 | Create `docs/planning/test-coverage.md` (or point `CLAUDE.md` and `testing.md` at `tickets/11-testing/COVERAGE-MATRIX.md`); reconcile the 80 % / no-gate / 68 % contradiction | — | ⬜ Todo |
| 7 | A CI check that fails if any `tests/e2e` file defines an inline `http.HandlerFunc` route handler (guards against the stub pattern returning) | grep-based lint | ⬜ Todo |
| 8 | A CI check that fails if `tests/integration` imports `go-sqlmock` or `miniredis` | — | ⬜ Todo |
| 9 | `go vet -tags integration,e2e ./tests/...` in the lint job (would have caught the 2 compile failures) | — | ⬜ Todo |
| 10 | A nightly workflow (`nightly.yml`) for fuzz, mutation, conformance, ZAP and k6 (TST-016/019/020/024/026) | — | ✅ Done (`nightly.yml`, `dast.yml`) |

## Harness / tooling needed
- `vladopajic/go-test-coverage` action; repository rulesets for the required checks.

## Done when
- [ ] Per-package gates are enforced on PRs
- [ ] The integration and e2e jobs are required on `main`
- [ ] The docs state one true policy, and the referenced plan file exists

## Related
TESTING-STRATEGY §3–4; TST-011, TST-014, TST-027.

## Fix 2026-11-28
- Case 3: `ci.yml` has an `integration` job (testcontainers on the runner's Docker) and an `e2e` job. Not yet marked required (repository ruleset, owner).
- Case 5 (part): `make test-integration`, `make test-e2e`; `make vet` also vets `-tags integration,e2e ./tests/...`; `docs/contributing/testing.md` "Running Tests" and the integration standards describe the harness.
- Case 8: the `integration` job fails if `tests/integration` mentions `go-sqlmock` or `miniredis`.
- Case 9: `go vet -tags integration,e2e ./tests/...` runs in the `integration` job. The six e2e "using resp before checking for errors" vet failures are fixed.

Left open: cases 1, 2, 4, 6, 7, 10. The e2e suites are still stub-backed (TST-014), so the `e2e` job is a compile-and-run gate, not real coverage.

## Fix 2026-11-28 (sweep 3)
- Case 1: per-package floors. `.github/coverage-floors.txt` (44 packages, measured 2026-12-03 one package at a time, floor = measured rounded down − 1) enforced in the `test` job by `scripts/coverage-floors.sh` (no new action or dependency). Ratchet rule documented.
- Case 2: `internal/server` removed from the Codecov ignore list (it holds the router authz composition). `internal/app` stays ignored.
- Case 3: `ci-gate` ("CI gate") needs proto, test, integration, e2e, lint, build, docker-image and frontend and fails unless all succeeded. Requiring that one check makes Integration and E2E required; how to set it is in the job comment and under TST-014. The `e2e` job is now a real tier (TST-014) with a 20 min timeout.
- Case 4: `-shuffle=on` (count=2) runs nightly (`unit-shuffled`), not on PRs, so order-dependent tests surface without blocking unrelated PRs; promote to the PR job after a clean week.
- Case 5: `make test-e2e` (real tier, -race), `make fuzz-smoke`, `make mutation`. No `conformance` target (TST-016 harness not built).
- Case 6: `docs/planning/test-coverage.md` created; `testing.md` states one policy (per-package floors + 68 % total) and no longer says "no hard gate" or "≥80 % is the CI floor"; its integration and e2e sections describe the real harnesses.
- Case 7: the `e2e` job fails if `tests/e2e` contains `chi.NewRouter(`, `http.HandlerFunc(func`, `httptest.NewServer(` or `newE2ERouter`.
- Case 10: `.github/workflows/nightly.yml` (fuzz matrix, shuffled unit tier, curated mutation). ZAP, k6 and conformance are not in it (TST-024/026/016 environments not built).

**Branch protection:** an admin must require "CI gate" on `main`/`develop`; a workflow cannot do it.

Left open: the branch-protection setting itself (admin), conformance/ZAP/k6 nightly jobs.

## Fix 2026-12-03
- The integration job now also runs the real-DB unit tests against a Postgres service and fails if any skips (TST-011 case 1).
- The nightly fuzz job carries each target's corpus between runs (TST-019).
- The e2e tier grew to about 10 minutes (no `-race`, loaded machine); `make test-e2e` now uses `-timeout=35m` and the `e2e` job 40 minutes.
Left: **owner action** — require "CI gate" on `main`/`develop` (a workflow cannot set it). The ZAP, k6 and conformance nightly jobs depend on TST-024, TST-026 and TST-016 (a deployed stack and external images) and are not added.

## Fix 2026-12-05 (conformance nightly)
- Case 10 (conformance part): `.github/workflows/nightly.yml` has a `conformance` job ("OpenID conformance") that runs `make conformance` (`tests/conformance/run.sh`, TST-016) and uploads `tests/conformance/results/` (JUnit, a summary and the suite's HTML exports) as `conformance-results`. A FAILED module or a WARNING missing from the allow-list fails the job.
- Case 5: `make conformance` and `make test-load-plans` added. The latter is DAT-011 test-plan row 3, run nightly by the new `load-plans` job.
- Left: **owner action**, require "CI gate" on `main`/`develop` (a workflow cannot set it). The ZAP and k6 nightly jobs depend on TST-024 and TST-026.

## Fix 2026-12-07
Case 10, the last nightly jobs: `.github/workflows/dast.yml` (schedule `41 4 * * *` and `workflow_dispatch`) runs ZAP (TST-024 cases 1–2) and the k6/ghz load smoke (TST-026 cases 3, 5, 6, 9). They did not need a deployed stack: each job builds the release image from the commit and starts it inside the job (`tests/load/stack/`: production mode behind an nginx TLS edge, Postgres 17 over TLS, Redis 7, every image pinned by digest), seeds it through the real API with generated credentials, and runs the tools in pinned containers on the stack network. A regression on `main` opens or comments on an issue (`tests/load/stack/report-regression.sh`), as the conformance job does. Details, findings and numbers are in the TST-024 and TST-026 Fix 2026-12-07 sections.

Left: **owner action**, require "CI gate" on `main`/`develop` (a workflow cannot set it).

**Tests:** `actionlint` 1.7.12 (with shellcheck) on `dast.yml` and `nightly.yml`; both jobs' steps run locally against the stack (see TST-024 and TST-026).

**DB:** none

