# ARC-008: Context, tracing, logging and transactions drop the request context by convention

| Field | Value |
|---|---|
| Status | 🟨 Partial (repository, transaction and request-scoped logging context done; platform `context.Background()` and the log calls of functions that take no context are open) |
| Type | Architecture · Maintainability (observability, cancellation) |
| Severity | Medium |
| Confidence | Confirmed (the effect on trace trees follows from otelgorm needing the statement ctx; not checked in a live Jaeger) |
| Component | `internal/platform/database/base_repository.go`, every `repository_*.go`, every `service_*.go` with spans, `internal/platform/security`, all `slog` call sites |

## Summary
`opentelemetry.md` requires that `context.Context` be passed through, that the tracer be named after the package, and that spans be `noun.verb`. The codebase standardised on a template that defeats all three:
- 338 of 345 manual spans are started as `_, span := otel.Tracer("service").Start(ctx, …)`. The derived ctx is thrown away, so nothing nests under them. 317 of them share the tracer name `"service"`, and span names mix four casings.
- `BaseRepository` and 392 repository methods take no `ctx` at all, so the `otelgorm` spans that `platform/config/db.go:54` installs have no request parent, and a timed-out request does not cancel its queries.
- 98 `s.db.Transaction(...)` calls run without `WithContext(ctx)`.
- 251 `slog.Info/Warn/Error` calls bypass the request-scoped logger that `LoggingMiddleware` puts in the ctx (it is read back only 3 times), so they lose `request_id`/`trace_id`. Log error keys are split between `"err"` (55) and `"error"` (30).

The tracing looks thorough, with ~490 `RecordError` calls, but the trace trees are flat.

## Evidence
The repeated template (`internal/tenant/service_tenant.go:90-96`, the same shape in 73 files):
```go
func (s *tenantService) Get(ctx context.Context, filter TenantServiceGetFilter) (*TenantServiceGetResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.list")
	defer span.End()
	tenantFilter := TenantRepositoryGetFilter(filter)
	result, err := s.tenantRepo.FindPaginated(tenantFilter)   // no ctx reaches the DB
```
The base repository has no ctx (`internal/platform/database/base_repository.go:108-113`):
```go
func (r *BaseRepository[T]) Create(entity *T) (*T, error) {
	if err := r.db.Create(entity).Error; err != nil {
```
Platform helpers manufacture their own ctx (`internal/platform/security/security.go:408-419`):
```go
func CheckRateLimit(identifier string) error {
	_, span := otel.Tracer("security").Start(context.Background(), "security.check_rate_limit")
	…
	ctx := context.Background()
```
The pattern to copy (`internal/authn/repository_user_lockout.go:61-63`, `internal/tenant/unit_of_work.go:87`):
```go
func (r *userLockoutRepository) RecordFailure(ctx context.Context, tenantID int64, …) (LockoutResult, error) {
	txErr := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
```

## Target pattern
TARGET-ARCHITECTURE R8, R13, R14.
- `ctx` is the first parameter of every repository method, and the code calls `r.db.WithContext(ctx)`. `BaseRepository` changes first; it is generic, so most repos inherit it.
- One `var tracer = otel.Tracer("github.com/maintainerd/maintainerd-auth/internal/<pkg>")` per package. Spans use `ctx, span := tracer.Start(ctx, "<entity>.<verb>")` in lower dot-case.
- Transactions go through `UnitOfWork.Do(ctx, …)` or `db.WithContext(ctx).Transaction`.
- Logs use `slog.InfoContext(ctx, …)` via a handler that pulls `request_id`/`trace_id` from ctx, or `response.LoggerFromContext(ctx)`. The error key is always `"error"`.

## Checklist
| # | Package | Spans dropping ctx | Repo methods without ctx | `s.db.Transaction` without ctx | ctx-less `slog` calls | Status |
|---|---|---|---|---|---|---|
| 1 | `internal/platform/database` (`BaseRepository`) | — | all 13 methods | — | — | ⬜ Todo |
| 2 | `internal/user` | 44 | 71 | 17 | 13 | ⬜ Todo |
| 3 | `internal/oauth` | 42 | 58 | 5 | 18 | ⬜ Todo |
| 4 | `internal/iam` | 37 (tracer `"service"`, bare `"list"`/`"create"` at `service_service.go:106,182`) | 47 | 24 | 0 | ⬜ Todo |
| 5 | `internal/client` | 21 | 38 | 15 | 0 | ⬜ Todo |
| 6 | `internal/authn` | 23 | 15 (3 of 18 have ctx) | 10 | 14 | ⬜ Todo |
| 7 | `internal/idp` | 23 | 23 | 18 | 2 | ⬜ Todo |
| 8 | `internal/tenant` | 23 | 11 (UoW has ctx ✅) | 0 | 2 | 🟨 Partial |
| 9 | `internal/mfa` | 21 | 27 | 0 | 11 | ⬜ Todo |
| 10 | `internal/branding` | 21 | 13 | 0 | 0 | ⬜ Todo |
| 11 | `internal/event` | 12 | 22 | 0 | 28 | ⬜ Todo |
| 12 | `internal/secpolicy` (`Load*Policy(repo, tenantID)` without ctx) | 9 | 10 | 1 | 4 | ⬜ Todo |
| 13 | `internal/authevent` | 7 | 11 | 0 | 12 | ⬜ Todo |
| 14 | `internal/setup` | 6 | — | 7 | 57 | ⬜ Todo |
| 15 | `internal/notifier` | 6 | 7 | 0 | 0 | ⬜ Todo |
| 16 | `internal/webhook` | 6 | 24 | 0 | 3 | ⬜ Todo |
| 17 | `internal/invite` | 5 | 9 | 1 | 0 | ⬜ Todo |
| 18 | `internal/federation` | 5 | 3 | 0 | 3 | ⬜ Todo |
| 19 | `internal/auditlog` | 1 | 3 | 0 | 0 | ⬜ Todo |
| 20 | `internal/platform/{cache,jwt,security,sms,email,dpop}` | 26 (security uses `context.Background()` 18×) | — | — | 56 | ⬜ Todo |
| 21 | `internal/app`, `internal/server`, `cmd/server` | 0 | — | — | 28 | 🟨 Partial |
| 22 | Dual APIs in `internal/platform/jwt` (`GenerateAccessToken` + `…WithContext`, `ValidateToken` + `…WithContext`) and `platform/security` (`ValidatePasswordPolicy` + `…WithContext`) | — | — | — | — | ⬜ Todo |

## How to enforce going forward
- Semgrep: `_, $SPAN := otel.Tracer(...).Start(...)` → error. Also `otel.Tracer("service")` → error.
- `tests/arch/repo_ctx_test.go`: every exported method on a `*…Repository` type takes `context.Context` first.
- golangci `contextcheck` + `forbidigo` `slog\.(Info|Warn|Error|Debug)\(` under `internal/<domain>/**` and `context\.Background\(\)` outside `cmd/` and tests.
- `sloglint` (`key-naming-case`, a `no-raw-keys`-style rule) for the `err`/`error` split.

## Related
PLT-014 (what is put into logs/spans), PLT-021, ARC-014, ARC-016

## Fix 2026-12-25
Every log call made where a context is in scope now passes it (`slog.*Context`), so a log line exported through the OpenTelemetry bridge carries the trace and span of its request. The error key is `error` everywhere; about 60 calls wrote `err`, which split log searches in two.

`errorlint` is at zero as well: sentinel errors are compared with `errors.Is`, typed errors with `errors.As`, and the Vault re-authentication error wraps both causes.

97 allow-list entries are deleted from `.golangci.yml` (626 to 529), among them all of `sloglint` and `errorlint`, so both rules now hold for new code without exceptions. Twelve of the 97 are G706 (log injection): gosec does not model the `Context` variants. The JSON handler escapes values, which was the recorded reason for each of them.

**Open:** 74 log calls in functions that take no context, 60 of them in the seeder, and `context.Background()` in `platform/{jwt,security,sms,email}`.

**Behaviour:** log output only. The key change matters to anyone who filters logs on `err`.
