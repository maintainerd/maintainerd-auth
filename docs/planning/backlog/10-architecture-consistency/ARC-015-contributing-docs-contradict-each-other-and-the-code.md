# ARC-015: The canonical-pattern docs contradict each other and the code, so there is no single pattern to follow

| Field | Value |
|---|---|
| Status | 🟨 Partial (rows 1–13, 16, 17 and the re-audit paths done; rows 14–15 are outside this repo; `.github/copilot-instructions.md` is HYG-005) |
| Type | Consistency · Maintainability (onboarding) |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `docs/contributing/{architecture,code-structure,testing,opentelemetry}.md`, `docs/features/clients.md`, `CLAUDE.md`, `AGENTS.md`, `codecov.yml`, `internal/app/app.go` |

## Summary
`CLAUDE.md` tells every contributor and agent to "follow the project file/layer structure in `docs/contributing/code-structure.md`". The docs describe a cleaner system than the one in the repo, and they disagree with each other on naming, return types, how services touch GORM, and what `internal/app` may contain. Several cited paths do not exist. Every contributor resolves these contradictions differently, so each feature ends up "coded its own way". This is the root of the owner's concern. Fixing the docs is cheap and is a prerequisite for enforcing anything (ARC-016).

## Evidence
Doc vs doc (`docs/contributing/architecture.md:416` vs `docs/contributing/code-structure.md:264-268`):
```text
| Avoid stuttering the package name | `user.Service`, not `user.UserService` |
— the project intentionally accepts both forms. Do not rename working symbols
```
Doc vs code (`docs/contributing/code-structure.md:78-80`). The named files do not exist in `internal/webhook`; the logic is in `internal/app/webhook_delivery.go`:
```text
  CRUD layers. For example `internal/webhook` keeps delivery-specific files such
  as `dispatcher.go`, `deliver.go`, `payload.go`, and `signer.go` because those
```
Stale paths (`docs/contributing/testing.md:1025`): `util.GenerateAccessToken … internal/service/login_service_test.go`. Neither the package nor the file exists.

## Target pattern
TARGET-ARCHITECTURE R27.
- `code-structure.md` is the single normative source, updated to the target in TARGET-ARCHITECTURE.
- `architecture.md` describes the system and links to it for rules.
- `testing.md` covers tests only.
- Every path cited in `docs/contributing` must exist, and every rule must name its enforcement (linter or test), or be marked "review-only".

## Checklist
| # | Doc (file:line) | Says | Code reality | Status |
|---|---|---|---|---|
| 1 | `docs/contributing/architecture.md:765` | "Cross-domain reads never `import` the other domain directly" | 133 import edges (ARC-010) | ⬜ Todo |
| 2 | `docs/contributing/architecture.md:368` | DI "no globals" | 23 globals, 94 func seams (ARC-003) | ⬜ Todo |
| 3 | `docs/contributing/architecture.md:379` | `App` exposes service interfaces, never concrete types | `App`/`server.Application` expose `*gorm.DB`, 10 repos, 2 handlers | ⬜ Todo |
| 4 | `docs/contributing/architecture.md:421` | "Navigation across aggregates goes through service calls, not GORM `Preload`" | 93 `Preload` calls, 52 shadow mappings (ARC-004) | ⬜ Todo |
| 5 | `docs/contributing/architecture.md:416` vs `code-structure.md:264-268` | avoid stutter vs both forms accepted | split usage (client 43/82, user 53/127 stuttered) | ⬜ Todo |
| 6 | `docs/contributing/code-structure.md:261` | "Accept interfaces, return concrete types" | 59/59 service and 76/76 repo constructors return interfaces (consistent, so change the doc) | ⬜ Todo |
| 7 | `docs/contributing/code-structure.md:78-80` | webhook keeps `dispatcher.go`/`deliver.go`/`payload.go`/`signer.go` | files absent; logic in `internal/app/webhook_delivery.go` | ⬜ Todo |
| 8 | `docs/contributing/architecture.md:597` | `platform/model` = shared persistence primitives | package has 0 importers | ⬜ Todo |
| 9 | `docs/contributing/testing.md:939` | "Services accept a `*gorm.DB`" | `tenant/unit_of_work.go:18` exists "so services do not depend on GORM" | ⬜ Todo |
| 10 | `docs/contributing/testing.md:63` + `codecov.yml:16-30` | `internal/app`/`internal/server` = pure wiring, no branching | 51 functions with cc ≥ 5 (ARC-011) | ⬜ Todo |
| 11 | `docs/contributing/testing.md:1025` | `util.GenerateAccessToken`, `internal/service/login_service_test.go` | do not exist | ⬜ Todo |
| 12 | `docs/contributing/opentelemetry.md:173,196,240` | `internal/email/email.go`, `internal/middleware/logging_middleware.go` | moved under `internal/platform/` | ⬜ Todo |
| 13 | `docs/contributing/opentelemetry.md:276` | tracer name = package name | 317 spans use `"service"` (ARC-008) | ⬜ Todo |
| 14 | `CLAUDE.md:11,17,24` and `AGENTS.md` (identical copy) | frontends live in sibling repos `maintainerd-auth-console`/`-identity` | they live in `web/console`, `web/identity`; sibling dirs do not exist | ⬜ Todo |
| 15 | `CLAUDE.md:69` | coverage gaps tracked in `docs/planning/test-coverage.md` | `docs/planning/` does not exist | ⬜ Todo |
| 16 | `docs/features/clients.md:174` | "every mutating client route requires `RequireStepUp`" | `POST /clients` has none (`internal/client/routes.go:43`) | ⬜ Todo |
| 17 | `internal/app/app.go:117` (code comment as doc) | "Handler creation is delegated to transport packages" | `services.go:173-178` builds two handlers | ⬜ Todo |
| 18 | `docs/contributing/database-migrations.md` | create-only migrations | 77/77 conform | ✅ Done |

## How to enforce going forward
- CI job: extract every backticked path matching `internal/…|cmd/…|docs/…` from `docs/contributing/*.md`, `CLAUDE.md` and `AGENTS.md`, and fail if one does not exist.
- Make `AGENTS.md` a symlink to `CLAUDE.md`, or generate one from the other, so they cannot drift.
- Each rule in `code-structure.md` carries an "Enforced by:" tag that links to the linter/test.

## Related
ARC-016, ARC-010, ARC-011, ARC-003

## Re-audit 2026-11-28 (HYG)
Still valid. A script resolving every `file:line` in docs/ found these extra dead references (docs/features/*.md are clean — 649 refs resolve):
- `docs/contributing/opentelemetry-list.md:39-342` — the whole checklist uses the pre-refactor `internal/service/<x>.go` layout (e.g. :50 `service/auth_event.go`, :123 `service/login.go`, :129 `service/login_template.go`, :327 `service/oauth_authorize.go`); unusable as a tracker.
- `docs/contributing/opentelemetry.md:89` `internal/rest/server/server.go`, `:113` `internal/grpc/server/server.go` (now `internal/server/*`).
- `docs/contributing/architecture.md:482-483` `service_oauth_authorize.go`, `service_oauth_token.go`, `handler_oauth_introspection_grpc.go`; `:507` `service_authorization.go`; `:515-516` `service_identity_provider.go`, `handler_identity_provider.go`; `:529-530` `service_security_setting.go`, `service_ip_restriction_rule.go`; `:555-556` webhook `dispatcher.go`, `deliver.go`, `signer.go` — none exist.
- `docs/features/webhooks.md:9` says webhook tables use "GORM AutoMigrate — no SQL migration files"; migrations 074-077, 079, 080 exist under `internal/platform/database/migration/` and prod code has no `AutoMigrate` call.
- Tracked `.github/copilot-instructions.md` is a third rules doc that contradicts the code — see HYG-005.

Rows 1–13, 16, 17 → ✅ Done (18 was already done). Rows 14–15: `CLAUDE.md`/`AGENTS.md` are not tracked in maintainerd-auth (they are local files in the checkout), so nothing to change here; `docs/planning/test-coverage.md` now exists, which settles row 15.
