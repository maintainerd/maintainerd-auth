# Test coverage plan

The standard every test must meet lives in
[`docs/contributing/testing.md`](../contributing/testing.md). This file is the
living plan: what is gated, where the numbers come from, and how to move them.

## What CI enforces

| Gate | Where | Rule |
|---|---|---|
| Total unit coverage | `ci.yml` test job, "Enforce coverage floor" | ≥ 68 %, generated code excluded |
| Per-package unit coverage | `ci.yml` test job, `scripts/coverage-floors.sh` | every package in `.github/coverage-floors.txt` at or above its floor |
| Codecov | `codecov.yml` | no project or patch drop over 1 % (`internal/server` is measured) |
| Integration tier | `ci.yml` `integration` job | real Postgres + Redis, no sqlmock/miniredis |
| E2E tier | `ci.yml` `e2e` job | production routers on the harness, no stub handlers |
| Route authorization table | `internal/server/testdata/route_authz.golden` | any route or guard change shows as a diff |
| Fuzz seeds | every `go test` | seed corpora of all `Fuzz*` targets |
| Fuzzing, shuffled order | `nightly.yml` | 10 min per target; unit tier with `-shuffle=on` |

`CI gate` is the one check branch protection requires; it fails unless every job
it lists succeeded (see the branch-protection note in `.github/workflows/ci.yml`).

## Floors and targets

Floors were measured per package on 2026-12-03 (`go test -cover`), minus one
point of tolerance. Targets: 95 % for security-critical packages (`platform/jwt`,
`platform/middleware`, `platform/dpop`, `platform/crypto`, `platform/mrn`,
`platform/signedurl`, `platform/cookie`, `platform/security`, `oauth`, `authn`,
`mfa`, `iam`), 85 % for domain packages.

Ratchet rule: when a PR raises a package's coverage, it raises that package's
floor too. A floor is never lowered without a reason in the PR description.

## Largest gaps (below target)

Lowest measured packages, in priority order for new tests: `event` (19.9 %),
`dashboard` (20.0 %), `auditlog` (36.5 %), `invite` (44.3 %), `platform/email`
(48.0 %), `federation` (54.9 %), `platform/sms` (53.5 %), `setup` (63.5 %),
`mfa` (71.1 %), `webhook` (73.5 %), `platform/security` (74.2 %).
