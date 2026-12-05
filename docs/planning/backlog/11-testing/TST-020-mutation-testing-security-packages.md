# TST-020: No mutation testing; coverage % hides that 15 of 25 sampled security guards can be deleted without a failing test

| Field | Value |
|---|---|
| Status | 🟨 Partial (cases 1, 3, 4, 5, 6) |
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
| 1 | Baseline `gremlins unleash` on each security package (above) | report killed/lived/not-covered per package, committed as `docs/testing/mutation-baseline.md` | ⬜ Todo |
| 2 | Curated "security guard" mutants, re-run nightly: each row of the guard mutation table, expressed as a gremlins mutant or a hand-written patch | every guard mutant is **killed** | ⬜ Todo |
| 3 | Efficacy gate per security package: killed / (killed + lived) ≥ current baseline, ratcheting to ≥ 85 % | nightly job fails on regression | ⬜ Todo |
| 4 | Operators enabled: conditionals-negation, conditionals-boundary, increment-decrement, invert-negatives, arithmetic-base, invert-logical, remove-self-assignments | config committed | ⬜ Todo |
| 5 | Diff-scoped run on PRs touching security packages (`--diff origin/main`), advisory comment only | — | ⬜ Todo |
| 6 | Surviving mutants are triaged: each gets a test or a documented equivalent-mutant waiver | waiver file reviewed by security CODEOWNERS | ⬜ Todo |

## Harness / tooling needed
- `github.com/go-gremlins/gremlins`, `.gremlins.yaml` per package group, and a nightly CI job (it can take 30–60 min with `-p`).
- Optional: a hand-rolled mutation runner for the curated guard patches (`git apply` → `go test ./pkg` → expect failure) for exact control of case 2.

## Done when
- [ ] The nightly mutation job exists with the per-package efficacy gate
- [ ] Every curated guard mutant is killed
- [ ] The baseline and trend are published

## Related
SECURITY-TEST-MATRIX guard table; TST-001 to TST-010.

## Fix 2026-11-28 (sweep 3)
Case 2 (curated guards): `scripts/mutation_guards.py` (`make mutation`, nightly job `mutation-guards`). Each of 12 mutants rewrites one exact guard snippet in a copy and runs the owning package with `go test -overlay`; the run fails if any survives or a snippet is stale. Guards: M08 PKCE downgrade, M12 refresh family revocation, RSA-PSS PS256-only, issuer allow-list, M13 step-up freshness, CSRF comparison, M30 first-party `aud`, M14 first-party gate mount, DPoP jti replay, M15 reset-link tenant, M16 upstream nonce, M40 workload client tenant. Local run: all 12 KILLED.

Left open: cases 1, 3, 4, 5, 6 (gremlins baseline, efficacy gate, operator config, diff-scoped PR runs, waiver file). gremlins was not added: its install could not be verified at a pinned version here.

## Fix 2026-12-03
Not advanced. Every remaining case depends on a mutation engine (gremlins or go-mutesting) installed at a pinned version, which cannot be downloaded and verified here. The curated `-overlay` guard mutants (case 2) keep running nightly. Plan: pin `gremlins` by version and checksum in the nightly job, record a per-package baseline, then add the efficacy gate, operator config, diff-scoped PR runs and the waiver file.
