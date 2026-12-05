# Architecture conformance — maintainerd-auth

Audited on 2026-10-15 against the working tree, including uncommitted changes. All numbers come from read-only tooling (`go list`, `go vet`, `go build`, `deadcode ./cmd/server`, a throw-away depguard config run with `golangci-lint` from `/tmp`, and AST/grep scans). `internal/platform/jwt/token_type.go` was excluded from every scan.

Scope: about 128k lines of non-test, non-generated Go (plus 34.8k lines of generated protobuf under `internal/platform/gen`). That is 24 domain/composition packages and 27 platform packages, plus `web/console` and `web/identity`. Of the 54k-line `internal/platform` total, 34.8k lines are generated proto and 4.8k are migrations, so only about 14.6k lines are hand-written platform code.

Status legend: `⬜ Todo` · `🟨 Partial` · `✅ Done`. Cell legend: ✅ conforms · 🟨 partial · ❌ violates · n/a.

---

## 1. The conventions (extracted from the docs)

Sources: **CS** = `docs/contributing/code-structure.md`, **AR** = `docs/contributing/architecture.md`, **TS** = `docs/contributing/testing.md`, **DM** = `docs/contributing/database-migrations.md`, **OT** = `docs/contributing/opentelemetry.md`, **CL** = `CLAUDE.md`/`AGENTS.md` (identical), **GL** = `.golangci.yml`, **PL** = `plan/15-rules-and-decisions.md`, **DF** = de-facto convention added by this audit.

| # | Convention | Source | Repo-wide status |
|---|---|---|---|
| C1 | Role-first file names: `model_*`, `repository_*`, `service_*`, `handler_*`, `handler_*_grpc`, `validation_*`, `routes.go`, `types.go`. Only create the roles a package really has. | CS, AR | 🟨 Partial |
| C2 | `types.go` holds wire DTOs only (json tags). `deps.go` holds consumer interfaces plus *untagged projections*. `foundation.go` holds aliases and one-line platform wrappers only. | CS | 🟨 Partial |
| C3 | No grab-bag files (`utils.go`, `helpers.go`). One dominant concept per file. | AR | 🟨 Partial |
| C4 | Test files mirror source names. Shared mocks go in `mock_test.go`/`mock_repos_test.go` using the function-field pattern. Helpers go in `http_testhelpers_test.go`/`testhelpers_test.go`. | CS, TS | 🟨 Partial |
| C5 | A handler parses, validates the DTO, calls the service, maps the result and responds. No GORM, no business rules. | AR (request lifecycle), CS | 🟨 Partial |
| C6 | A service holds business rules and transaction boundaries. No HTTP request/response handling in service files. | CS, AR | 🟨 Partial |
| C7 | A repository only does tenant-scoped data access. | AR (multi-tenancy) | 🟨 Partial |
| C8 | Model files contain only fields, table names and hooks. No business logic. | CS | ✅ Mostly |
| C9 | Cross-domain access goes only through consumer interfaces in `deps.go` plus adapters in `internal/app`. A domain never imports another domain. | AR (Platform Boundary), CS | ❌ Violated (133 import edges) |
| C10 | `internal/platform/*` is domain-agnostic and never imports `internal/<domain>` (the "hard rule"). | CS, AR | ❌ Violated (`platform/runner` → `setup/seeder`, 15 more into `shared`/`authctx`) |
| C11 | `internal/app` is the composition root only, with no domain behaviour. `App` exposes service interfaces, never concrete types. | CS, AR (DI) | ❌ Violated |
| C12 | `internal/server` owns transport only. | CS, AR | 🟨 Partial |
| C13 | Services return `apperror` types, never raw `errors.New`. Handlers translate through `HandleServiceError`/`ToGRPCError`. | CS (naming) | 🟨 Partial |
| C14 | JSON responses use the `platform/response` envelope helpers. | AR (platform table) | ✅ Mostly |
| C15 | Request validation lives in DTO `Validate()` methods (ozzo) in `validation_*.go`. | CS | 🟨 Partial |
| C16 | DTO naming is `{Entity}{Action}RequestDTO` / `{Entity}ResponseDTO` / `{Entity}FilterDTO`. Models carry no DTO suffix, and models are not returned on the wire. | CS | 🟨 Partial |
| C17 | Naming: all-caps acronyms; receivers `h`/`s`/`r`/`a`; `ErrXxx` sentinels; `-er` single-method interfaces. Stutter: AR says avoid it, CS says both forms are accepted (the docs disagree). | CS, AR | ✅ receivers · 🟨 rest |
| C18 | Manual constructor DI with **"no globals"**. Interfaces live on the consumer side. Accept interfaces, return concrete types. | AR (DI), CS | ❌ Violated (23 process-wide globals) |
| C19 | `context.Context` is the first parameter and is passed through. | OT | ❌ Violated (392 repo methods take no ctx) |
| C20 | Tracer name = package name. Span name = `noun.verb`. `RecordError` + `SetStatus` on failure. | OT | ❌ Violated (317 spans use tracer `"service"`, 338 of 345 drop the derived ctx) |
| C21 | Logs use slog with the request-scoped logger (`response.WithLogger`/`LoggerFromContext`). | OT | ❌ Violated (257 ctx-less global calls, 3 `LoggerFromContext`) |
| C22 | Services own transactions. Repositories expose `WithTx`. | AR (patterns) | 🟨 Partial (3 styles) |
| C23 | Cross-aggregate references are IDs. Navigation across aggregates goes through service calls, **not GORM `Preload`**. Each domain owns its own models. | AR (naming rules) | ❌ Violated (52 shadow table mappings; 93 `Preload` calls, e.g. 21× `Preload("Tenant")`; 89 call sites pass relation names into repositories) |
| C24 | Package-level function injection is used sparingly, and only for stateless utilities. | TS | ❌ Violated (94 function-variable seams) |
| C25 | Tests sit in the same package beside the source. Integration/e2e tests live under `tests/` with build tags. No `os.Setenv`. Deterministic clocks. `t.Parallel()` where safe. Must pass `-race`. | TS | 🟨 Partial (tags ✅, 16 `os.Setenv`, 20 `t.Parallel` in 541 files) |
| C26 | Migrations are create-only: `NNN_create_<table>_table.go`. | DM, CL, PL | ✅ Done (77/77) |
| C27 | Lint is `govet` + `staticcheck` only. Nothing enforces C1–C24. | GL | ❌ Gap |
| C28 | `cmd/server`: a tiny `main` calls `run(ctx)`, focused bootstrap files, and every function has a purpose comment. | CS | ✅ Done |
| C29 | Contributing docs are the single source of truth and match the code. | CL | ❌ Drifted |
| C30 | "Fix the target, never bulldoze": minimal diffs, never remove code you do not understand. This governs the migration plan. | PL | n/a (process) |
| D1 | Size: files ≤ 1000 lines, functions ≤ 100 lines, cyclomatic complexity ≤ 20. | DF | ❌ 12 files, 91 funcs, 63 funcs |
| D2 | No dead code and no `lint:ignore U1000`. | DF | ❌ 81 unreachable funcs, 9 suppressions |
| D3 | One definition per rule or helper (no copy-paste across packages). | DF | ❌ |
| D4 | Constants instead of magic strings (status, permissions, log keys). | DF | 🟨 |
| D5 | Domain code does not read global config or env deep inside packages. | DF | ❌ |
| D6 | REST and gRPC share the service call, validation and tenant resolution. | DF | 🟨 |
| D7 | Guards (authn, permission, step-up, tenant boundary, audit, rate limit) are applied uniformly from one declared policy. | DF | ❌ |
| D8 | Background workers share one lifecycle (`Run(ctx)`, started from `cmd/server/workers.go`). | DF | 🟨 |
| D9 | Comments explain *why* in a few lines. Decisions and history go in ADRs. | DF | 🟨 |

---

## 2. Package × convention matrix — structure and layering

Columns: **C1** file roles · **C2** types/deps/foundation purity · **C4** tests/mocks layout · **C5** thin handlers · **C6** no transport in services · **C7/C23** persistence ownership · **C9** no sibling-domain imports (depguard edge count) · **Status** remediation status.

| Package | C1 roles | C2 types/deps/foundation | C4 tests & mocks | C5 handlers | C6 services | C7/C23 persistence | C9 imports | Status |
|---|---|---|---|---|---|---|---|---|
| app | 🟨 `adapters_*` naming ok; `webhook_delivery.go` is domain code | n/a | 🟨 6 tests only; coverage-ignored | n/a | n/a | ❌ 29 `NewBaseRepository` shadow repos + 38 raw query calls | n/a (root) | ⬜ Todo |
| auditlog | ✅ | ✅ | 🟨 no service test, no mock file | ❌ handler calls repo directly (`handler_management_audit_log.go:79,115`); parses page/limit by hand | ✅ | ✅ | ✅ 0 | ⬜ Todo |
| authctx | ✅ types only | ✅ | n/a | n/a | n/a | n/a | ✅ | ✅ Done |
| authevent | 🟨 `service_event_constants.go` is not a service; `partition.go` | ✅ | 🟨 `handler_test_helpers_test.go` (non-standard name); no mock file | ✅ | ✅ | ✅ | ✅ 0 (it is a de-facto kernel imported by 9 pkgs) | 🟨 Partial |
| authn | 🟨 `token_helper.go`, `request_context.go` | ❌ `deps.go` maps 10 foreign tables | 🟨 `mock_repos_test.go` only; 14 non-mirroring tests (`service_coverage_test.go`, `handler_refresh_test.go`) | 🟨 rate-limit + `LogSecurityEvent` in 4 handlers | ✅ | ❌ via shadow models | ❌ 16 (secpolicy ×10, branding, notifier, authevent) | ⬜ Todo |
| branding | ✅ (+`client_branding_resolver.go`) | ✅ | ✅ `mock_repos_test.go` + `http_testhelpers_test.go` | ✅ | ✅ | ✅ | ✅ 0 | 🟨 Partial |
| client | 🟨 `client_matrix.go`, `config_mapping.go`, `cors_origins.go`, `redirect_match.go` | ❌ `deps.go` maps 7 foreign tables; DTO+`Validate` in `handler_client_role.go` | ✅ `mock_test.go` + `http_testhelpers_test.go` | ✅ | 🟨 `cors_origins.go` queries `*gorm.DB` outside a repo | ❌ shadow models; 39 preloads | ❌ 5 | ⬜ Todo |
| dashboard | ❌ `handler.go`/`service.go` (no role suffix) | ✅ | 🟨 | ✅ | ❌ service is raw SQL on `users`/… (`service.go:51`) | ❌ queries foreign tables | ✅ | ⬜ Todo |
| event | ❌ HTTP handler + DTOs inside `service_management.go:228-427`; `helpers.go`; `*Impl` types | 🟨 no `deps.go`; service results carry json tags | ❌ 439 test lines for 2724 src; no mock file | ✅ | ❌ `service_management.go` imports chi + response (depguard) | 🟨 models json-tagged | ✅ 0 | ⬜ Todo |
| federation | 🟨 `helpers.go`, `http_client.go` | 🟨 `deps.go` maps `clients` | 🟨 `handler_test_helpers_test.go`; no mock file | ✅ | ✅ | 🟨 1 shadow | 🟨 1 (auditlog) | 🟨 Partial |
| iam | ✅ (+`grpc_helpers.go`, `policy_evaluator.go`, `token_invalidator.go`) | ❌ `deps.go` maps 6 foreign tables | ✅ `mock_test.go` | ✅ | ✅ | ❌ shadow models | ❌ 18 (incl. `tenant`) | 🟨 Partial |
| idp | 🟨 `encryption.go`, `provider_profiles.go`, `saml_*.go` | ❌ `deps.go` maps 8 tables **and** holds logic (`ValidateTenantAccess` `deps.go:247`); 8 untagged structs in `types.go` | ✅ `mock_test.go` | ✅ | 🟨 services take `*http.Request` (`service_saml.go:113`, `service_saml_slo.go:212`) | ❌ shadow models | ❌ 9 (incl. `authn`, `client`) | ⬜ Todo |
| invite | ✅ | ❌ `deps.go` maps 5 tables | 🟨 `handler_test_helpers_test.go` | ✅ | 🟨 6 raw `tx.` queries | ❌ shadow models | ❌ 3 | ⬜ Todo |
| mfa | 🟨 no `validation_*.go` (validation lives in service) | 🟨 `deps.go` maps `users`; extra model inside `service_mfa.go:211` | ✅ `mock_test.go` | ✅ | ✅ | ❌ `s.db.Model(&User{})` writes `users` (`service_mfa.go:376,505,892`) | ❌ 4 | ⬜ Todo |
| notifier | ✅ | ✅ | ✅ `mock_repos_test.go` | ✅ | ✅ | ❌ its tables are read directly by `platform/email` + `platform/sms` | ✅ 0 | 🟨 Partial |
| oauth | 🟨 10 non-role files (`cleanup_runner.go`, `sweeper.go`, `startup_signing_key.go`…) | ❌ `foundation.go` holds business logic (secret match, scope checks); `deps.go` + `api_audience.go` map 9 tables | 🟨 `mock_repos_test.go` only; 13 non-mirroring tests | 🟨 `handler_signing_key.go:57` decides status from `err.Error()` | 🟨 `service_authorize.go:293` sets HTTP status codes | ❌ `cleanup_runner.go:26-35` builds 5 other domains' repos | ❌ 29 (9 domains) | ⬜ Todo |
| secpolicy | 🟨 7 policy-library files (`*_policy.go`, `session_helpers.go`) | ✅ | ✅ `mock_test.go` | ✅ | ✅ | ✅ | ✅ 0 (kernel imported by 7 pkgs) | 🟨 Partial |
| server | ✅ names per CS | n/a | 🟨 tests exist but coverage-ignored | n/a | ❌ builds services/repos (`handlers.go:150`, `router.go:100`) | ❌ `Application` carries `*gorm.DB` + 10 repos | n/a | ⬜ Todo |
| setup | 🟨 DTOs in `service_setup_provision.go` (9) | ❌ `deps.go` imports 5 domains and re-exports `user.NewProfileResponseDTO` (`deps.go:59`) | ✅ `mock_test.go` | ✅ | ✅ | ❌ uses other domains' repositories directly | ❌ 25 (incl. seeder) | ⬜ Todo |
| shared | ❌ not "thin value types": branding theme data (381 lines), IAM tiers, global resolver | n/a | ✅ | n/a | n/a | n/a | ✅ | ⬜ Todo |
| tenant | ✅ (doc's own example) | ✅ consumer interfaces (`AccessActor`), no shadow tables | ✅ all four helper files + `isolation_test.go` | ✅ | ✅ (`UnitOfWork`) | ✅ | 🟨 8 (auditlog, authevent, branding, event, secpolicy) | 🟨 Partial |
| user | ✅ | ❌ `deps.go` maps 7 foreign tables; DTOs in 4 handler files | 🟨 `mock_test.go` only; 11 non-mirroring tests | ❌ 5 handlers call `userRepo` for tenant isolation (`handler_profile.go:41`, `handler_user_consent.go:139,211`, `handler_user_trusted_device.go:180,231`, `handler_data_erasure.go:92`) | ✅ | ❌ raw SQL on `user_sessions`/`oauth_refresh_tokens` (`service_user.go:764-776`) | ❌ 14 | ⬜ Todo |
| webhook | ❌ the delivery pipeline files promised by CS (`dispatcher.go`, `deliver.go`, `payload.go`, `signer.go`) do not exist; the logic is in `internal/app/webhook_delivery.go` | 🟨 DTOs in `handler_subscription.go`, `handler_replay.go` | 🟨 `handler_new_test.go`, `model_new_test.go` | ❌ 3 handlers call repos (`handler_delivery_history.go:40,48`, `handler_replay.go:121,133`, `handler_subscription.go`) | ✅ | 🟨 uses `event.EventTypeRepository` | 🟨 1 | ⬜ Todo |
| webui | ✅ (build-tagged embed) | n/a | ✅ | n/a | n/a | n/a | ✅ | ✅ Done |

## 3. Package × convention matrix — cross-cutting conventions

Columns: **C13** errors · **C14** envelope · **C15** validation · **C16** DTO vs model · **C19–21** ctx, tracing, logging · **C22** transactions · **C18/C24** DI and globals · **D6** REST/gRPC parity · **D7** guards (step-up and management audit on mutating routes) · **Status**.

| Package | C13 errors | C14 envelope | C15 validation | C16 DTO/model | C19–21 ctx/trace/log | C22 tx | C18/C24 DI & globals | D6 REST/gRPC | D7 guards | Status |
|---|---|---|---|---|---|---|---|---|---|---|
| app | n/a | n/a | n/a | n/a | 🟨 starts goroutine at wiring (`services.go:196`) | n/a | ❌ mutates 14 globals/hooks (`services.go:247-513`) | n/a | n/a | ⬜ Todo |
| auditlog | ❌ hand-written 500s, 0 `HandleServiceError` | ✅ | ❌ manual `strconv` query parsing | ✅ | ❌ repo has no ctx | n/a | ✅ | n/a | ✅ read-only | ⬜ Todo |
| authevent | ✅ | ✅ (CSV export raw, justified) | ✅ | ✅ | ❌ 7 spans drop ctx; 11 repo methods without ctx | n/a | 🟨 variadic `readers ...AuditConfigReader` | n/a | ✅ | 🟨 Partial |
| authn | ✅ 212 apperror | ✅ | ✅ 9 validation files | ✅ | ❌ 23 spans drop ctx; 15 of 18 repo methods without ctx | 🟨 `s.db.Transaction` without ctx | ❌ `publicTenantResolver` global + 16 func vars; nil → MFA/lockout/revocation disabled (`service_login.go:86-90`) | n/a | ❌ rate limit split between handlers and services | ⬜ Todo |
| branding | ✅ | ✅ | ✅ | 🟨 `model_branding.go` json-tagged | ❌ 21 spans drop ctx | ✅ | ✅ | n/a | ❌ 9 mutations: no step-up, no audit | ⬜ Todo |
| client | ✅ 117 apperror | ✅ | ✅ | ✅ | ❌ 21 spans drop ctx; 38 repo methods without ctx | 🟨 | 🟨 3 func vars (`service_client.go:356-358`) | ✅ shares service; `assertCallerMayActOnTenant` | 🟨 step-up 16/17 (create missing; doc says "every") | 🟨 Partial |
| dashboard | 🟨 | ✅ | n/a | ✅ | ❌ raw queries, no ctx | n/a | ❌ built from `*gorm.DB` in server | n/a | ✅ read-only | ⬜ Todo |
| event | ✅ | ✅ | ❌ no validation file | 🟨 service results json-tagged | ❌ 12 spans drop ctx; `os.Getenv("RABBITMQ_URL")` (`amqp.go:45`) | ✅ | 🟨 `Start()` without ctx | n/a | ❌ guarded by `webhook-endpoint:*` perms; no step-up/audit | ⬜ Todo |
| federation | ✅ | ✅ | ✅ **service-level, shared by REST+gRPC** (reference) | 🟨 model json-tagged | ❌ 5 spans drop ctx | ✅ | 🟨 3 func vars | 🟨 shares validation; gRPC `resolveTenant` lacks caller-tenant check (`…_grpc.go:168`) | ❌ no step-up (IAM-020) | 🟨 Partial |
| iam | ✅ 132 apperror | ✅ | ✅ | ✅ | ❌ 37 spans drop ctx, tracer `"service"`, span `"list"` (`service_service.go:106`) | 🟨 | ❌ type-assertion package setters (`service_policy.go:158,168`, `service_service.go:99`) | ✅ **reference**: DTO `Validate()` reuse + `resolveIAMTenant` + `assertCallerMayActOnTenant` | 🟨 step-up 19/24 | 🟨 Partial |
| idp | 🟨 263 apperror + 12 `fmt.Errorf` | ✅ | ✅ | 🟨 | ❌ 23 spans drop ctx | 🟨 | ❌ 10 func vars | n/a | 🟨 step-up 4/15 | ⬜ Todo |
| invite | ✅ | ✅ | ✅ | ✅ | ❌ | 🟨 | 🟨 `os.Getenv("INVITE_TTL_HOURS")` (`service_invite.go:42`) | n/a | 🟨 2/3 | 🟨 Partial |
| mfa | ✅ 173 apperror | ✅ | 🟨 validation in service, not DTO | ✅ | ❌ 21 spans drop ctx | 🟨 | ❌ 14 func vars (`service_mfa.go:53-60`, `service_webauthn.go:30-39`, `handler_mfa.go:23-24`) | n/a | 🟨 admin reset audited only as auth event | ⬜ Todo |
| notifier | ❌ 0 apperror; raw repo errors fall to the default 500 | ✅ | ✅ | 🟨 json tags with `json:"-"` on credentials | 🟨 | ✅ | ✅ | n/a | ❌ SMTP/SMS credential writes: no step-up, no audit | ⬜ Todo |
| oauth | ✅ RFC `OAuthError` (211) | ✅ RFC writers in handlers (justified) | ✅ 8 files | ✅ | ❌ 42 spans drop ctx; 58 of 59 repo methods without ctx | 🟨 | ❌ 7 resolver/store globals + 11 func vars + 3 in-memory singletons | 🟨 introspect only | 🟨 signing-key lifecycle unaudited | ⬜ Todo |
| secpolicy | ✅ | ✅ | ✅ | 🟨 json-tagged model | ❌ `Load*Policy(repo, tenantID)` without ctx | ✅ audit row inside tx | ✅ | n/a | 🟨 own audit table; IP rules 0/4 step-up | 🟨 Partial |
| server | 🟨 two mappers (REST/gRPC) disagree on gorm sentinels | ✅ | n/a | n/a | 🟨 | n/a | ❌ sets `email.RedisClient`, `sms.RedisClient`, step-up reader, 2 tenant resolvers, DPoP binder (`rest.go:58-60`, `handlers.go:173-206`) | 🟨 9 copies of `resolveTenant` | ✅ gRPC default-deny map + single audit interceptor (**reference**) | ⬜ Todo |
| setup | ✅ | ✅ | ✅ | ❌ DTOs in a service file | ❌ | 🟨 | ❌ 5 func vars incl. `setupRunSeeders`, config via func vars | ✅ | ✅ | ⬜ Todo |
| shared | n/a | n/a | n/a | n/a | n/a | n/a | ❌ `tenantRefResolver` global returns `uuid.Nil` when unwired | n/a | n/a | ⬜ Todo |
| tenant | ✅ | ✅ | ✅ (gRPC reuses `ValidateRateLimitConfig` etc.) | ✅ | ❌ 23 spans drop ctx | ✅ **`UnitOfWork` with ctx (reference)** | 🟨 variadic optional deps; 4 handler setters | ✅ `grpcAuthorizeTenantManagement` | 🟨 step-up 6/10 | 🟨 Partial |
| user | ✅ 228 apperror | ✅ | 🟨 REST validates; gRPC `CreateUser`/`UpdateUser` skip it | ✅ | ❌ 44 spans drop ctx; 71 repo methods without ctx | 🟨 | ❌ 6 func vars; `NewAccountService` has 17 params | ❌ validation and tenant boundary diverge | 🟨 step-up 24/45 | ⬜ Todo |
| webhook | ✅ | ✅ | ✅ | 🟨 json-tagged models | ❌ 24 repo methods without ctx | ✅ | ✅ | n/a | ❌ 7 mutations: no step-up, no audit | ⬜ Todo |

## 4. Package × convention matrix — hygiene

Columns: **D1** size (files > 1000 lines / funcs > 100 lines / funcs cc > 20) · **D2** unreachable funcs (`deadcode`) · **D3** duplicated helpers · **C17** naming · **D9** comments (history-narrative comment lines, non-test) · **D5** config/env reads · **Status**.

| Package | D1 size | D2 dead | D3 duplicates | C17 naming | D9 comments | D5 config | Status |
|---|---|---|---|---|---|---|---|
| app | 🟨 0 / 1 (`initServices` 386 lines) / 0 | ✅ 0 | ❌ `writeJSON`, `computeWebhookSignature` live here | ✅ | 🟨 5 | 🟨 | ⬜ Todo |
| auditlog | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ Done |
| authevent | ✅ 0/0/1 | ✅ | 🟨 `stringValue`/`boolValue`/`intValue` copies | ✅ | ✅ 0 | ✅ | 🟨 Partial |
| authn | ❌ 1 / 17 / 12 (`RegisterPublic` cc=57) | ❌ 5 | ❌ `stringClaim`, `validateUsernameCharset`, `clientTenantID` | ✅ | ❌ 20 | ❌ `os.Getenv("CAPTCHA_SECRET")` (`service_register.go:163`) | ⬜ Todo |
| branding | ✅ | ❌ 6 (template Create/Delete handlers unrouted) | ❌ theme defaults also in `shared` and the seeder | 🟨 stutter 6 | ✅ 2 | ✅ | ⬜ Todo |
| client | ❌ 2 / 9 / 5 (`service_client.go` 2836 lines; `Update` 19 params) | 🟨 1 | ❌ `ValidateTenantAccess`, `UserActor`/`ServiceActor`, `grpcPagination`, `coalesceAuthEventService` | ❌ ~60 capitalised locals (`Client, err :=`, `ClientUUID`); stutter 43/82 | ❌ 16; 12 blocks ≥ 15 lines | 🟨 | ⬜ Todo |
| dashboard | ✅ | ✅ | ✅ | ❌ role-less file names | ✅ | ✅ | 🟨 Partial |
| event | ✅ | ✅ | 🟨 `toServiceResult` | 🟨 `*Impl` suffix; stutter 10 | ✅ | ❌ env read | 🟨 Partial |
| federation | ✅ 0/1/1 | ✅ | ✅ | ✅ | 🟨 6 | 🟨 `config.AppPublicHostname` | ✅ Done |
| iam | 🟨 1 / 7 / 4 | ✅ | ❌ `ValidateTenantAccess`, `UserActor`, `toPermissionServiceDataResult` | ✅ | 🟨 8 | ✅ | 🟨 Partial |
| idp | ❌ 1 / 9 / 8 (`service_federation.go` 2205 lines, 50 funcs) | 🟨 2 | ❌ `ValidateTenantAccess`, `stringClaim`, `toTenantServiceDataResult`, `mapFromJSON` | ✅ | 🟨 9 | ❌ `config.HMACSecretKey` | ⬜ Todo |
| invite | 🟨 0/1/2 (`SendInvite` cc=38) | 🟨 1 | 🟨 `publicAuthSurface` | 🟨 stutter 5 | ✅ 1 | ❌ env read | 🟨 Partial |
| mfa | ❌ 1 / 1 / 1 (`service_mfa.go` 2100 lines, 40-method interface) | ✅ | ❌ `isRedeemableBackupCodeHash` | 🟨 | ❌ 11 | 🟨 | ⬜ Todo |
| notifier | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ Done |
| oauth | ❌ 2 / 16 / 6 | ❌ 10 (incl. the whole back-channel logout notifier) | ❌ `clientTenantID`, replay guards | 🟨 `OAuth*` prefix on 86 types | ❌ 33 | ❌ 11 global config reads | ⬜ Todo |
| secpolicy | ✅ 0/0/3 | 🟨 3 | ❌ `DefaultPasswordPolicy` (also in `platform/security`, different baseline) | ✅ | 🟨 3 ("aliases exist in FOUR places") | ✅ | 🟨 Partial |
| server | 🟨 0 / 4 / 1 | 🟨 1 (`int64Claim` with `lint:ignore`) | ❌ `int64Claim`/`stringSliceClaim`/`stringClaim` (drifted copies of middleware) | ✅ | 🟨 7 | ❌ `os.Getenv("APP_FRONTEND_IDENTITY_HOSTNAME")` duplicates `config` (`rest.go:94`) | ⬜ Todo |
| setup | ❌ 0 / 6 / 5 (`CreateAdmin` 240 lines) | 🟨 1 (seeder `SystemBrandingThemeDefaults`) | ❌ seeder branding defaults (drifted copy of `shared`) | ✅ | 🟨 7 | 🟨 | ⬜ Todo |
| shared | ✅ | ✅ | ❌ branding defaults (twin in seeder) | ✅ | ✅ | ❌ reads frontend hostnames from config | ⬜ Todo |
| tenant | ✅ 0/1/2 | 🟨 3 (`ValidateTenantAccess*` dead copy) | 🟨 | 🟨 stutter 38/62 | 🟨 6 | ✅ | 🟨 Partial |
| user | ❌ 3 / 12 / 4 | 🟨 4 | ❌ `ValidateTenantAccess`, `validateUsernameCharset`, `isRedeemableBackupCodeHash`, `grpcPagination`, `toTenantServiceDataResult` | 🟨 stutter 53/127 | ❌ 38 | ✅ | ⬜ Todo |
| webhook | ✅ | ✅ | ✅ | 🟨 stutter 14/27 | ✅ | ✅ | ✅ Done |

## 5. Platform packages (C10 domain-agnostic, C18 globals, C19 ctx, D2 dead)

| Package | Domain-agnostic? | Imports domain/leaf | Mutable globals | ctx | Dead funcs | Notes | Status |
|---|---|---|---|---|---|---|---|
| apperror | ✅ | ✅ none | ✅ | n/a | 0 | **Reference** for error types and gRPC mapping | ✅ Done |
| cache | ✅ | 🟨 `authctx` | ✅ | ❌ 7 spans drop ctx | 4 | | 🟨 Partial |
| config | ✅ | ✅ | ❌ about 40 exported config vars read from 15 packages; `activeSecretManager` | 🟨 | 2 | | 🟨 Partial |
| cookie | ✅ | 🟨 `shared` | 🟨 reads config globals | n/a | 0 | `SetAuthCookies(w, interface{})` | 🟨 Partial |
| crypto | ✅ | ✅ | ❌ exported mutable funcs `EncryptAtRest`/`DecryptAtRest`/`GenerateIdentifier`/`GenerateOTP` (swapped by tests) | n/a | 0 | | ⬜ Todo |
| database | ✅ | ✅ | ✅ | ❌ `BaseRepository` has no ctx on any method (`base_repository.go:109-256`) | 0 | migrations are the **reference** for C26 | ⬜ Todo |
| dpop | ✅ | ✅ | ✅ | ✅ | 7 (in-memory `NonceManager`, `Middleware`) | superseded code left in place | 🟨 Partial |
| email | ❌ queries `email_config`, `email_templates`, `tenants` (`email.go:55,63`, `factory.go:28,38`, `template.go:99`) | 🟨 `shared` | ❌ `RedisClient` set by server | 🟨 | 0 | owns notifier/branding data access | ⬜ Todo |
| gen | ✅ generated | ✅ | ✅ | n/a | n/a | core repo puts generated code at top-level `gen/` | ✅ Done |
| geoip, jsonutil, ptr, retry, pagination, valid, logging, telemetry | ✅ | ✅ | ✅ (telemetry counters acceptable) | ✅ | 0–2 | | ✅ Done |
| jwt | ✅ | ✅ | ❌ key store, JTI checker, issuer allowlist (`app/issuer_allowlist.go:59`) | 🟨 dual APIs (`X` and `XWithContext`) | 8 | | ⬜ Todo |
| middleware | 🟨 holds auth policy (permission, step-up, tenant runtime, maintenance) | 🟨 `authctx`, `shared` (12 imports) | ❌ CORS resolver, session validator, step-up TTL reader, DPoP binder, `OnAccessDenied` | ✅ | 7 | leaks `err.Error()` (`jwt_middleware.go:115,122`, `session_middleware.go:112`) | ⬜ Todo |
| model | n/a | ✅ | ✅ | n/a | whole package (0 importers) | documented in AR and excluded from coverage, but unused | ⬜ Todo |
| mrn | 🟨 IAM resource-name format | ✅ | ✅ | n/a | 1 | | ✅ Done |
| response | ✅ | ✅ | ✅ | ✅ | 0 | **Reference**; but it imports gorm/ozzo/cookie and owns the logger ctx key | 🟨 Partial |
| runner | ❌ | ❌ **`setup/seeder`** (`seeder.go:4`), so it transitively depends on 7 domains | 🟨 `RunSeeders`, `rotateKeys` func vars | ✅ | 0 | hard-rule violation | ⬜ Todo |
| security | ❌ lockout, threat detection and password-policy business rules | ✅ | ❌ `rateLimiterClient` (fails open when unset), `OnAccountLockout`/`OnNewDeviceLogin`/`OnImpossibleTravel` hooks | ❌ `CheckRateLimit` uses `context.Background()` (`security.go:410-419`) | 5 | | ⬜ Todo |
| signedurl | ✅ | ✅ | 🟨 mutex-guarded `defaultSigner`; exported func vars | ✅ | 2 | | 🟨 Partial |
| sms | ❌ queries `sms_config`, `sms_templates`, `tenants` (`factory.go:22-37`, `template.go:67`) | 🟨 `shared` | ❌ `RedisClient`, `httpClient` | 🟨 | 0 | | ⬜ Todo |
| templates/emailtemplate | 🟨 seed content, used only by `setup/seeder` | ✅ | ✅ | n/a | 0 | belongs with branding/seeder | 🟨 Partial |

---

## 6. Web apps matrix (`web/console`, `web/identity`)

| # | Convention (de-facto, from the better half of each app) | console | identity | Status |
|---|---|---|---|---|
| W1 | Folder layout `pages/ components/ hooks/ services/api/ store/ lib/ utils/ types/` | ✅ | ✅ | ✅ Done |
| W2 | One axios instance with an interceptor that normalises errors into `ApiError` (reads `error`/`code`, step-up retry, 401 refresh) | ✅ `services/api/client.ts` (362 lines) | ✅ `services/api/client.ts` (371 lines), **diverged copy** | 🟨 Partial |
| W3 | Resource service modules use `_lib` helpers (`createResourceApi`, `unwrap`) | ❌ 1 module uses `createResourceApi` (`users`), about 6 use `unwrap`, about 28 hand-roll `if (response.success && response.data) … throw new Error(response.message…)` | 🟨 `unwrap` in mfa/account/oauth; hand-rolled in auth/tenants/public-client | ⬜ Todo |
| W4 | Server state goes through react-query hooks in `hooks/use<Resource>.ts`; pages do not import `services/api` | ✅ 35/42 hooks use react-query; 4 pages import services and 8 use `useQuery` directly | ❌ 3/7 hooks; 20 pages import services directly; 5 pages fetch in `useEffect` | ⬜ Todo |
| W5 | Redux Toolkit only for session state (`store/auth`, `store/tenant`) | ✅ | ✅ | ✅ Done |
| W6 | Forms use react-hook-form plus schemas in `lib/validations` | 🟨 33 RHF; 5 pages with raw `<form>` | 🟨 13 RHF; 1 raw | 🟨 Partial |
| W7 | Errors reach users via `useToast` | ✅ 97 users | ✅ 32 users | ✅ Done |
| W8 | Naming: kebab-case dirs, PascalCase components, co-located `*.test.tsx` | ✅ 146 kebab dirs, 0 `__tests__` | ✅ | ✅ Done |
| W9 | TypeScript `strict` and no `any` | ✅ 0 `any` | ✅ 0 `any` | ✅ Done |
| W10 | Shared UI/platform code comes from one source (`@maintainerd/ui`, per plan/15) | ❌ 85 files copied between the two apps (30 identical, 55 already diverged); neither app depends on `@maintainerd/ui` | ❌ same | ⬜ Todo |
| W11 | Lint/TS config shared | 🟨 eslint identical; `tsconfig.app.json` differs by `resolveJsonModule` | 🟨 | 🟨 Partial |

---

## 7. What is already consistent and should be kept

| Area | Evidence | Status |
|---|---|---|
| Receiver names | 555 handler receivers are `h`, 577 service receivers `s`, 437 repository receivers `r`; no `this`/`self` | ✅ Done |
| Role-first file names in domain packages | 17 of 20 domain packages follow `model_/repository_/service_/handler_/validation_` | ✅ Done |
| Error types | `apperror` is used by every service layer except notifier/auditlog. OAuth uses RFC-shaped `OAuthError` throughout (211 sites) | ✅ Done |
| Response envelope | Every JSON API handler uses `platform/response`. Hand-written writers exist only where the RFCs require them (`oauth/handler_token.go:264-277`, discovery, health) | ✅ Done |
| Validation library | One library (ozzo-validation) in 44 `validation_*.go` files; no second validator | ✅ Done |
| Model → DTO mapping | Mapping functions live in handlers in 13 of 14 packages. Models are mostly tag-free (54/73) | ✅ Done |
| gRPC permission model | One default-deny method → permission map (`server/grpc_permissions.go`) plus one audit interceptor (`server/grpc_audit_interceptor.go`) | ✅ Done |
| gRPC → service reuse | Every `*_grpc.go` handler calls the same service as REST and maps with `apperror.ToGRPCError` (0 repository calls) | ✅ Done |
| Migrations | 77/77 follow `NNN_create_<table>_table.go`; create-only policy is honoured | ✅ Done |
| Test tiers | All 25 files under `tests/` carry `e2e`/`integration` build tags; unit tests sit beside sources | ✅ Done |
| Build health | `go build ./...` and `go vet ./internal/... ./cmd/...` are clean | ✅ Done |
| `cmd/server` | Thin `main` → `run(ctx)`, focused bootstrap files, ctx-driven workers in `workers.go` | ✅ Done |
| Permission-string drift guard | `setup/seeder/004_permission_enforcement_test.go` cross-checks route permission literals against the seeded catalog | ✅ Done |
| Web discipline | Strict TS, zero `any`, consistent folder and file naming, react-query + RTK split in the console | ✅ Done |

## Re-audit 2026-11-28
Matrices re-checked against the code by a blind pass; counts and verdicts still hold (domain imports: oauth→9 domains, setup→7, `platform/runner → setup/seeder`; 19 `logAudit` copies; ≈465/470 repository methods without ctx; step-up missing on WIF/webhook/notifier/event routes). New row for section 3, "single issuer of access tokens": ❌ authn, user, idp, mfa, federation, oauth each mint their own (ARC-022).
