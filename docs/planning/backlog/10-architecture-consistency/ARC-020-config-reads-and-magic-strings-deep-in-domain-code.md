# ARC-020: Configuration is read from globals and env deep inside domain code, and magic strings stand in for constants

| Field | Value |
|---|---|
| Status | 🟨 Partial (row 13 done; rows 5–10, 12 and the remaining duplicated literals stay open) |
| Type | Consistency · Testability |
| Severity | Low |
| Confidence | Confirmed |
| Component | `internal/{authn,event,invite,oauth,idp,mfa,federation,client,setup,shared,server}`, `internal/platform/{security,middleware}` |

## Summary
`platform/config` loads about 40 exported package variables. Domain packages read them wherever they need a value: `config.AppPublicHostname` in 9 packages, `config.HMACSecretKey` in idp, `config.AppEncryptionKey` in oauth. Some packages skip config entirely and call `os.Getenv`:
- `CAPTCHA_SECRET` in an authn service;
- `RABBITMQ_URL` in event;
- `INVITE_TTL_HOURS` in invite;
- `APP_FRONTEND_IDENTITY_HOSTNAME` in the server, even though `config.AppFrontendIdentityHostname` already exists. That gives the same setting two sources.

Tests then have to mutate process-wide state, which is why `os.Setenv` appears 16 times in tests despite `testing.md` forbidding it. Separately:
- permission names are 512 string literals (270 in `routes.go`, kept honest only by the seed-catalog regex test);
- 47 production `"active"` literals sit beside `shared.StatusActive`;
- event-route management reuses `webhook-endpoint:*` permissions;
- 175 copies of `"Tenant not found in context"` and ~100 `"Invalid … UUID"` literals exist.

## Evidence
Two sources for one setting (`internal/server/rest.go:93-97`):
```go
			portOrDefault(os.Getenv("APP_CONSOLE_PORT"), defaultConsolePort),
			webui.Console(internalRouter, publicRouter, os.Getenv("APP_FRONTEND_IDENTITY_HOSTNAME")),
```
…while `internal/shared/frontend.go` reads `config.AppFrontendIdentityHostname` for the same host. Env read inside a domain service (`internal/invite/service_invite.go:42`):
```go
	if v := os.Getenv("INVITE_TTL_HOURS"); v != "" {
```
Raw status literals next to the constant (`internal/iam/service_role.go:571`, `internal/dashboard/service.go:83`):
```go
		if role.IsDefault && status != "active" {
	if err := base.Session(&gorm.Session{}).Where("status = ?", "active").Count(&out.Active).Error; err != nil {
```

## Target pattern
TARGET-ARCHITECTURE R20 + R23.
- `cmd/server` loads config once.
- `internal/app` passes typed `Config` structs (`authn.Config{PublicHostname, CaptchaEnabled}`, `invite.Config{TTL}`) into constructors.
- Domains never import `platform/config` or `os`.
- Permission names are generated constants from the seed catalog (`iam/permissions_gen.go`), statuses use `shared.Status*`, and repeated user-facing error strings are constants in the response helper.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/server/rest.go:93-97` | `os.Getenv` for ports + identity hostname (duplicates `config`) | ⬜ Todo |
| 2 | `internal/authn/service_register.go:163` | `os.Getenv("CAPTCHA_SECRET")` in a service | ⬜ Todo |
| 3 | `internal/event/amqp.go:45` | `os.Getenv("RABBITMQ_URL")` | ⬜ Todo |
| 4 | `internal/invite/service_invite.go:42` | `os.Getenv("INVITE_TTL_HOURS")` | ⬜ Todo |
| 5 | `internal/platform/security/captcha.go:36,52,64`, `otp_logging.go:10`, `internal/platform/middleware/security_middleware.go:193,200` | env reads in platform helpers, bypassing `platform/config` | ⬜ Todo |
| 6 | `internal/oauth` (`config.AppPublicHostname` ×9, `config.AppEncryptionKey` ×2) | global config reads | ⬜ Todo |
| 7 | `internal/idp` (`AppPublicHostname` ×2, `HMACSecretKey` ×2), `internal/mfa` (×3 + `GetEnvOrDefault`), `internal/authn` (×2), `internal/federation` (×2), `internal/client` (×1), `internal/invite` (`AppPrivateHostname` ×2) | global config reads | ⬜ Todo |
| 8 | `internal/shared/frontend.go` | reads frontend hostnames from config | ⬜ Todo |
| 9 | `internal/setup/bootstrap_config.go:19`, `service_setup.go:795` | config wrapped in func vars for tests | ⬜ Todo |
| 10 | 16 `os.Setenv` in tests (`internal/authn/mock_repos_test.go`, `service_forgot_password_test.go`, `service_forgot_password_timing_test.go`, …) | violates `testing.md` | ⬜ Todo |
| 11 | Raw `"active"` in production code (47), e.g. `internal/iam/service_role.go:571`, `internal/dashboard/service.go:83`, `internal/setup/service_setup.go:138,471`, `internal/app/webhook_delivery.go:429`, `internal/platform/middleware/multi_issuer_middleware.go:140`, `internal/authn/service_sms_login.go:353` | literal vs `shared.StatusActive` (685 uses) | ⬜ Todo |
| 12 | Permission literals: 270 in `internal/*/routes.go`, 512 total; gRPC map `internal/server/grpc_permissions.go` repeats them | strings in two registries | 🟨 Partial (seed test cross-checks REST) |
| 13 | `internal/event/routes.go:35,50,53,56` | event-route management gated by `webhook-endpoint:*` | ⬜ Todo |
| 14 | 175 × `"Tenant not found in context"`, 25 × `"Invalid user UUID"`, 17 × `"Invalid auth client UUID"`, … | copy-pasted response literals | ⬜ Todo |

## How to enforce going forward
depguard deny `platform/config` under `internal/<domain>/**`; `forbidigo` `os\.(Getenv|LookupEnv|Setenv)` outside `platform/config` and `cmd/`; `goconst` (min-occurrences 3) on non-test code. Generate permission constants from the seeder and extend `004_permission_enforcement_test.go` to the gRPC map.

## Related
PLT-012 (`APP_ENV` handling), ARC-003, ARC-007, ARC-016

Rows 1, 2, 3, 4, 11 → ✅ Done.

## Fix 2026-12-04
- Row 14 part: `"Tenant not found in context"` (176 sites) and `"User not found in context"` (46) are `resp.MsgTenantNotInContext` / `resp.MsgUserNotInContext` in `platform/response`. Response bodies unchanged.
- Open: row 5 (CAPTCHA/OTP-log/trusted-proxy env reads in platform; moving them into `config.Init` changes when the value is read and how tests set it), 6–8 (global config reads in domains need constructor injection), 9, 10, 12, 13 (changing the event-route permission is a behaviour change), and the remaining duplicated `Invalid <x> UUID` literals.

**Tests:** `TestSharedResponseMessagesAreConstants` in `tests/arch/config_test.go` (0 violations). Ran all 17 packages whose handlers changed, `./tests/arch`.

**DB:** none

## Fix 2026-12-05
Row 13 (owner decision D10): event routes have their own permissions. The seeder adds `event-route:read|create|update|delete` (hyphenated, matching `webhook-endpoint:*`) to every tenant; super-admin receives them like every non-self permission, and `event-route` is a reserved namespace (`internal/iam/validation_permission.go`). `/event-routes` (GET list/one, POST, PUT, DELETE) now requires `event-route:*` instead of `webhook-endpoint:*`; `GET /event-types` accepts `webhook-endpoint:read` or `event-route:read`; `/tenant-event-types` stays on `webhook-endpoint:*`. There is no event-route gRPC surface. Console: `/events` access rule accepts either read permission, the Events & Webhooks tabs follow the permissions, and the route toggles are disabled without `event-route:create` / `event-route:update`. The route golden records middleware names only, so it is unchanged. Existing databases get the new permissions when the tenant is seeded again (owner recreates the DB).

**Tests:** `internal/event` TestConfigRoute_EventRoutesUseEventRoutePermissions; `internal/setup/seeder` TestSeededPermissionsSatisfyTheValidator (new names); `internal/iam` reserved-namespace case `event-route:delete`; console `src/pages/events/EventsAndWebhooksPage.test.tsx`, `src/lib/access.test.ts`.

**DB:** none
