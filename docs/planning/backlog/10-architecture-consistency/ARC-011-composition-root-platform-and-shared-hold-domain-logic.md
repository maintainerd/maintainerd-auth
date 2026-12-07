# ARC-011: `internal/app`, `internal/server`, `internal/platform` and `internal/shared` hold domain logic, much of it in coverage-ignored packages

| Field | Value |
|---|---|
| Status | 🟨 Partial (row 2 done: the machine-client permission SQL moved to the client domain; the registration-flow grant cap moved from `internal/app` into authn; shadow repos, gRPC authz decision, platform security/email/sms policy, shared tier/resolver still open) |
| Type | Architecture · Tech debt · Testability |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `internal/app`, `internal/server`, `internal/platform/{security,middleware,email,sms,templates,model,runner}`, `internal/shared`, `codecov.yml`, `docs/contributing/testing.md` |

## Summary
The docs define clean roles:
- `internal/app` is "wiring only… does not own domain behavior";
- `internal/server` is the "transport host";
- `internal/platform` contains only things that "could be dropped into an unrelated service unchanged";
- `internal/shared` is "a thin leaf for value types shared by three or more unrelated domains".

`codecov.yml` and `testing.md` exclude `internal/app` and `internal/server` from coverage as "pure wiring / DI — no branching logic". In practice:
- **app** contains the whole webhook delivery pipeline (HMAC signing, jittered backoff, delivery state machine, replay), a permission resolver and 29 shadow repositories (ARC-004). So `internal/webhook` lacks the `dispatcher.go`/`deliver.go`/`payload.go`/`signer.go` files `code-structure.md` promises.
- **server** contains the gRPC authN/authZ decision (`authenticateAndAuthorizeGRPC`, 110 lines, cc 21).
- **platform** contains lockout, threat-detection and registration-throttling business rules, DB lookups of notifier/branding tables, seed content and a dead package.
- **shared** contains 381 lines of branding theme data, IAM permission tiers and a global resolver.

The highest-risk logic is in the least-tested and least-visible places.

## Evidence
`internal/app/webhook_delivery.go:264-270`, a signature scheme in the composition root:
```go
func computeWebhookSignature(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
```
`codecov.yml:16-19` vs reality:
```yaml
#   1. Pure wiring / DI  — no branching logic (cmd/server, internal/app, internal/server)
```
There are 51 functions with cc ≥ 5 in `internal/app` + `internal/server`, including `authenticateAndAuthorizeGRPC` (`internal/server/grpc_interceptors.go:203`, cc 21) and `clientPermissionResolver.ResolvePermissions` (`internal/app/adapters_oauth_client_perms.go:20`, cc 11).

Tenant-scoped business rules in "domain-agnostic" platform code: `internal/platform/security/threat.go:53-113` (`CheckRegistrationRateLimit(ctx, tenantID, ip, perHour)`, per-tenant/user device keys).

## Target pattern
TARGET-ARCHITECTURE R1, R2, R25.
- `app` = constructors + adapters calling owner services. Nothing else, and no function with cc > 5.
- `server` = routers/servers/interceptors that delegate decisions to a domain or platform policy package that has tests.
- `platform` = mechanisms (rate-limit counters, hashing, signing primitives). Domain policy (thresholds, keys per tenant/user, which table holds a provider config) moves to `secpolicy`/`notifier`/`branding`.
- `shared` keeps only constants/value types used by three or more domains.

## Checklist
| # | File / package | Current content | Belongs in | Status |
|---|---|---|---|---|
| 1 | `internal/app/webhook_delivery.go` (447 lines) | delivery fan-out, `attemptOnce` state machine, HMAC signing, backoff, retry/replay/broker functions | `internal/webhook/{dispatcher,deliver,payload,signer}.go` | ⬜ Todo |
| 2 | `internal/app/adapters_oauth_client_perms.go:20-98` | permission resolution with raw SQL | `iam` or `client` service + adapter | ✅ Done (`client.ClientService.ResolvePermissions`, no adapter; ADR-0005 unit C part 13) |
| 3 | `internal/app/adapters_*.go` (29 `NewBaseRepository`) | shadow repositories | owner services (ARC-004) | ⬜ Todo |
| 4 | `internal/app/services.go:196`, `:443-513` | starts a goroutine at wiring; defines security hook closures inline | `cmd/server/workers.go`; injected ports | ⬜ Todo |
| 5 | `internal/server/grpc_interceptors.go:203-313,333-392` | gRPC authentication/authorization decision logic (cc 21, cc 13) | tested policy package (e.g. `platform/middleware` gRPC side or `iam`) | ⬜ Todo |
| 6 | `internal/server/router.go:337-351` (`stepUpTTLAdapter`), `adapters_middleware.go:126` (`toAuthUser`, cc 10) | config parsing and auth mapping in transport | `secpolicy` / `app` adapters with tests | ⬜ Todo |
| 7 | `internal/platform/security/{security,threat,password_policy}.go` | lockout, threat detection, registration throttling, default password baseline | `secpolicy` (policy) + `platform/security` (mechanism) | ⬜ Todo |
| 8 | `internal/platform/middleware/{permission_middleware,maintenance,tenant_status,management_client_middleware,first_party_middleware}.go` | auth/tenant policy | acceptable as middleware, but policy inputs should be injected ports (ARC-003) | 🟨 Partial |
| 9 | `internal/platform/email/*`, `internal/platform/sms/*` | provider lookup from domain tables + system-tenant fallback rule | `notifier` (config) + `branding` (templates) behind ports | ⬜ Todo |
| 10 | `internal/platform/templates/emailtemplate/*` | seed email bodies, used only by `setup/seeder` | `branding` or `setup/seeder` | ⬜ Todo |
| 11 | `internal/platform/model/base.go` | unused (`0` importers), but documented in `architecture.md` and ignored in `codecov.yml` | delete | ⬜ Todo |
| 12 | `internal/platform/runner/seeder.go` | wraps `setup/seeder` | inject from `app` (ARC-010) | ⬜ Todo |
| 13 | `internal/shared/branding_theme_defaults.go` (381 lines) | branding data (also duplicated in seeder, ARC-005) | `branding` | ⬜ Todo |
| 14 | `internal/shared/permission_tier.go` | elevated-permission policy | `iam` (kernel port) | ⬜ Todo |
| 15 | `internal/shared/tenant_ref.go` | global resolver (ARC-003) | injected port | ⬜ Todo |
| 16 | `internal/shared/{constants,domain,frontend}.go` | value types, eTLD+1 helper, frontend URL builder | `constants` stays; `domain.go` → `platform`; `frontend.go` reads config → inject | 🟨 Partial |
| 17 | `codecov.yml:28-30`, `docs/contributing/testing.md` "Folders that do NOT need a unit test" | `internal/app`, `internal/server` excluded as "no branching logic" | keep the exclusion only after 1–6 are moved | ⬜ Todo |

## How to enforce going forward
- `tests/arch/wiring_test.go`: fail if any function in `internal/app` has cc > 5, or if `internal/app` contains crypto/hmac/net/http imports.
- depguard: `internal/platform/**` may not import `gorm.io/gorm` except `platform/database` and `platform/config`. Platform code then cannot know domain tables.
- `shared/` gets a package doc listing what is allowed. Additions need three consumers (arch test counting importers).

## Related
PLT-015 (webhook retrier claims), PLT-003 (SMS cost controls), ARC-004, ARC-005, ARC-010, ARC-014

## Fix 2026-12-04
- Row 1 done: the webhook delivery pipeline left `internal/app`: `internal/webhook/deliver.go` (fan-out, attempt, backoff, retry, replay, retrier adapter) and `signer.go` (HMAC signature, now pinned by a test vector). The broker arm and the shared payload builder moved to `internal/event/deliver_broker.go`.
- Row 10 done: seed email bodies moved from `platform/templates/emailtemplate` to `setup/seeder/emailtemplate` (their only user).
- Row 11: already done before this batch (`platform/model` no longer exists).
- Row 12 done: `platform/runner/seeder.go` deleted; `setup` calls `seeder.RunAll` and `cmd/server` calls `seeder.RefreshSystemBranding` directly.
- Row 13 done: system theme palettes and released-default hashes moved from `shared` to `branding`.
- Open: rows 2–9, 14–17. Row 17 (codecov exclusion of app/server) stays until 2–6 move.
- Not touched: `web/console/src/pages/branding/templates/themeTokens.ts:380` still cites `internal/shared/branding_theme_defaults.go` in a comment (web/ was out of scope).

**Tests:** `TestCompositionRootHoldsNoMechanism` (internal/app imports no crypto/*, net/http, math/rand; 0 violations). R19 allow-list loses `internal/app/webhook_delivery.go:deliverToWebhooks`. Ran `./internal/{webhook,event,app,setup,setup/seeder,branding,shared}`, `./cmd/server`, `./tests/arch`.

**DB:** none

## Fix 2026-12-06

Row 2 done (ADR-0005 unit C, part 13, branch `arc-c-client-sql`). `internal/app/adapters_oauth_client_perms.go` (98 lines, `clientPermissionResolver.ResolvePermissions`, cc 11) and its test are deleted. The two queries now live with the tables they start from, in the client domain: `ClientPermissionRepository.FindGrantedPermissionNames` (`client_permissions`) and `ClientRoleRepository.FindInheritedPermissionNames` (`client_roles`). `client.ClientService.ResolvePermissions` trims the audience, runs both and merges them in the same order with the same de-duplication. `client.ClientService` satisfies `oauth.ClientPermissionResolver` and `federation.ClientPermissionResolver` directly, so no adapter replaces the old one. The logic is now in a measured package with unit tests: `TestClientService_ResolvePermissions`, `TestClientPermissionRepository_FindGrantedPermissionNames` and `TestClientRoleRepository_FindInheritedPermissionNames`.

Open: rows 3-9 and 14-17.

## Fix 2026-12-06

ADR-0005 unit C, part 19 (branch `arc-c-app-raw-sql`). The redeem-time registration-flow grant cap (same-tenant, active, non-system roles without a management-plane permission) was business logic and raw SQL in `internal/app/adapters_authn_invite.go`. It is now `authn.registerService.grantableRoleIDs`, reading the flow's roles from `idp.RegistrationFlowService.FlowRoleIDs` and the roles and their permissions from `iam.RoleService`; the adapter embeds those services and forwards nothing. `idpRegistrationFlowInviteCounter` and `idpRolePermissionNameReader` (raw SQL in `adapters_idp.go`) are deleted; the invite repository and the iam role service serve those ports. Test: `TestGrantableRoleIDs`.

Open: rows 3-9 and 14-17.
