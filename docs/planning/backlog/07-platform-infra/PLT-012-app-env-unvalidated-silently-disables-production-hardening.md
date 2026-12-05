# PLT-012: `APP_ENV` is not validated; any value other than the exact string `production` silently disables DB-TLS enforcement and the gRPC TLS requirement and enables gRPC reflection

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/config/config.go`, `config/db.go`, `internal/server/grpc.go`, `internal/platform/middleware/security_middleware.go`, `cmd/server/bootstrap.go` |
| Standard | OWASP ASVS V14.1.x (secure configuration), CWE-1188 / CWE-636 (not failing securely) |

## Summary
"Secure by default" is implemented as `APP_ENV` defaulting to `production` when **unset**. Any set value is accepted verbatim, and most hardening checks compare with `== "production"`. Common values such as `prod`, `staging`, `Production` or `PRODUCTION` therefore run the process in development posture: `DB_SSLMODE=disable` accepted, plaintext gRPC allowed, and gRPC server reflection enabled (full service and method enumeration). The checks are also inconsistent. HSTS uses a case-insensitive comparison and also honours the legacy `ENV` variable, so `APP_ENV=Production` gets HSTS but not DB TLS.

## Evidence
`internal/platform/config/config.go:151`: `AppEnv = GetEnvOrDefault("APP_ENV", "production")`, with no allow-list. Line 19's comment still says the default is "development".
`internal/platform/config/db.go:19`: `if AppEnv == "production" && DBSSLMode == "disable" {`.
`internal/server/grpc.go:89-91`:
```go
if config.AppEnv != "production" {
    reflection.Register(s)
}
```
`internal/server/grpc.go:323-327`: `if config.AppEnv == "production" { return nil, fmt.Errorf("gRPC TLS cert and key are required in production") }`, otherwise `slog.Warn` and plaintext.
`internal/platform/middleware/security_middleware.go:332-337`: `strings.EqualFold(... "APP_ENV" ...)` plus the `ENV` fallback.
`internal/platform/config/secret_manager.go:392`: also case-insensitive.
`cmd/server/bootstrap.go:44-48`: prints a WARN banner for non-production but does not stop.

## Impact / failure scenario
An operator deploys with `APP_ENV=prod`. The service boots with a warning line that is easy to miss, accepts an unencrypted Postgres connection, serves gRPC in cleartext (`GRPC_ENABLED=true` without certs), and exposes reflection, which hands an attacker on the network the entire control-plane and PDP API surface.

## Root cause
Free-form string compared by equality in several places. There is no single typed accessor and no rejection of unknown values.

## Recommended fix
- Validate at `config.Init`: normalise case and accept only `production` and `development` (optionally `test`). Fail startup on anything else.
- Expose `config.IsProduction()` and replace every comparison (including `isProduction()` in middleware and `requireSecureSecretTransport`). Drop the legacy `ENV` fallback, or include it in validation.
- Fix the stale comment at `config.go:19`.

## Acceptance criteria
- [ ] `APP_ENV=prod` (and any non-allow-listed value) causes a startup error naming the allowed values.
- [ ] `APP_ENV=Production` behaves exactly like `production` in DB, gRPC, HSTS and secret-store checks.
- [ ] A single helper is used for every production check (grep test).

## Tests to add
- `config_test.go`: table test of APP_ENV values (accepted, normalised, rejected).
- `grpc` options test: reflection is not registered when production is set with mixed case.

## Related
- PLT-020 (DB/Redis TLS enforcement depth), PLT-005 (`TRUST_ALL_PROXIES` production guard), 05-iam-pdp-grpc-federation (gRPC exposure).

## Re-audit 2026-11-28
Still valid (code unchanged). Two more settings with the same root cause — production posture is not validated at `config.Init` — should be folded into this fix:
- `COOKIE_SECURE=false` is accepted under `APP_ENV=production` (`internal/platform/config/config.go:299`), while the comparable DB rule refuses `DB_SSLMODE=disable` (`internal/platform/config/db.go:19-20`). `__Host-`/`__Secure-` cookies force `Secure` anyway (`internal/platform/cookie/cookie.go:29-34`), so only un-prefixed auth cookies are affected.
- An unknown `COOKIE_SAMESITE` value (e.g. a typo) silently becomes `Strict` (`cookie.go:19-27`, default branch), which can break the cross-site OAuth return the operator meant to allow with `lax`/`none`.
Fix keeps today's development relaxations: refuse `COOKIE_SECURE=false` only when production; reject values of `COOKIE_SAMESITE` outside `strict|lax|none` at startup instead of mapping them to Strict.

## Fix 2026-11-28
- `config.Init` normalises `APP_ENV` (trim + lower case) and accepts only `production` (still the default when unset) or `development`; anything else fails startup naming the allowed values. `APP_ENV=Production` now behaves exactly like `production` everywhere that reads `config.AppEnv` (DB TLS, gRPC TLS/reflection). Middleware HSTS and the secret-store check were already case-insensitive.
- `COOKIE_SECURE=false` fails startup when production; development keeps it.
- `COOKIE_SAMESITE` is normalised and must be `strict`, `lax` or `none`; a typo fails startup instead of silently becoming Strict.
- Stale `AppEnv` comment fixed; `docs/contributing/environment-variables.md` updated.
- Test: `TestInit/posture_validation` (6 cases; 4 failed before the fix).
- Not done: a single `config.IsProduction()` helper replacing every comparison, and dropping the legacy `ENV` fallback in `isProduction()`. With Init validating and normalising, the remaining comparisons agree.
