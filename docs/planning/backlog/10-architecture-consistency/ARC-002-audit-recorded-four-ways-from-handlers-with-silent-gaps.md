# ARC-002: Audit and security events are recorded four different ways, from handlers, through optional setters that silently no-op

| Field | Value |
|---|---|
| Status | 🟨 Partial (open: audit as a required service dependency with a typed `Change{Before,After}` written in the unit of work, rows 1–7 and 11–16 moving into services, and the `security.LogSecurityEvent` channel, row 17) |
| Type | Security-relevant design · Consistency |
| Severity | High |
| Confidence | Confirmed |
| Component | `internal/{iam,client,tenant,idp,invite,user,federation}/handler_*.go`, `internal/server/handlers.go`, `internal/server/grpc_audit_interceptor.go`, `internal/secpolicy`, `internal/authevent`, `internal/platform/security` |

## Summary
"Something privileged happened" is recorded through four unrelated mechanisms:
1. The management audit log. REST writes it from **handlers**, gRPC from **one interceptor**.
2. A separate `security_settings_audit` table that only secpolicy uses.
3. `authevent` rows, which mfa admin MFA resets also use.
4. `security.LogSecurityEvent`, which only goes to slog and only authn and middleware use.

The REST variant is 19 copy-pasted `logAudit` helpers. Each one returns silently when its logger is nil. The logger arrives through a post-construction `SetAuditLogger` call that must be remembered once per handler in `internal/server/handlers.go`. That has already been forgotten once (the WIF handler). Each handler also hand-builds its own `changes` JSON (40 `json.Marshal(map[string]any{…})` sites). Whole packages (branding, notifier, webhook, event, signing keys) record nothing (PLT-013). Because audit lives in the transport, any new transport or caller of the service skips it.

## Evidence
Optional, fail-silent logger in every write handler (`internal/iam/handler_role.go:33-39`; the same shape appears in 19 files):
```go
func (h *RoleHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

func (h *RoleHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	if h.auditLogger == nil {
		return
	}
```
Wiring by memory, with a recorded miss (`internal/server/handlers.go:157-192`):
```go
al := application.AuditLogger
h.service.SetAuditLogger(al)
h.api.SetAuditLogger(al)
…
// Granting a keyless-auth trust rule is at least as audit-worthy as using one;
// this handler was the only write-path handler missing from this block.
h.wif.SetAuditLogger(al)
```
Contrast: gRPC has one choke point (`internal/server/grpc_audit_interceptor.go:26-95`). secpolicy writes its own audit row **inside the transaction** (`internal/secpolicy/service_setting.go:290-343`). mfa's admin reset writes an `authevent` instead (`internal/mfa/service_mfa.go:850-901`).

## Target pattern
TARGET-ARCHITECTURE R17. Use one `Auditor` port (kernel interface in `auditlog`) as a **required** constructor dependency of every service that mutates management state. Call it from the service with a typed `Change{Before, After}` that redacts sensitive fields, inside the unit of work where the write happens. This is the `secpolicy/service_setting.go` pattern. The gRPC interceptor then becomes a backstop or goes away. `authevent` stays for authentication telemetry. `security.LogSecurityEvent` merges into `authevent` or is limited to non-persistent debug logging.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/iam/handler_{api,permission,policy,role,service}.go` | handler `logAudit` copy + `SetAuditLogger` | ⬜ Todo |
| 2 | `internal/client/handler_client.go:32`, `handler_client_role.go` | handler `logAudit` copy (15 hand-built `changes` JSON) | ⬜ Todo |
| 3 | `internal/tenant/handler_tenant.go`, `handler_member.go`, `handler_setting.go` | handler `logAudit` copy | ⬜ Todo |
| 4 | `internal/idp/handler_provider.go`, `handler_registration_flow.go`, `handler_federation.go` | handler `logAudit` copy | ⬜ Todo |
| 5 | `internal/invite/handler_invite.go` | handler `logAudit` copy | ⬜ Todo |
| 6 | `internal/user/handler_user.go`, `handler_account.go`, `handler_profile.go:56`, `handler_setting.go`, `handler_user_consent.go`, `handler_user_trusted_device.go`, `handler_data_erasure.go` | 7 handler `logAudit` copies | ⬜ Todo |
| 7 | `internal/federation/handler_workload_identity_federation.go` | handler `logAudit` copy (was unwired until recently) | ⬜ Todo |
| 8 | `internal/server/handlers.go:157-192` | 20 `SetAuditLogger` calls by hand | ⬜ Todo |
| 9 | `internal/server/grpc_audit_interceptor.go` | single interceptor (good shape, wrong layer) | 🟨 Partial |
| 10 | `internal/secpolicy/service_setting.go:290-343`, `repository_settings_audit.go` | separate `security_settings_audit` table, in-tx (good shape, separate store) | 🟨 Partial |
| 11 | `internal/mfa/service_mfa.go:850-901` (`AdminResetMFA*`) | privileged admin action recorded only as an auth event | ⬜ Todo |
| 12 | `internal/branding/handler_{branding,email_template,sms_template}.go` | no audit at all | ⬜ Todo |
| 13 | `internal/notifier/handler_{email,sms}_config.go` | no audit at all (credential changes) | ⬜ Todo |
| 14 | `internal/webhook/handler_{endpoint,subscription,replay}.go` | no audit at all | ⬜ Todo |
| 15 | `internal/event/handler_config.go`, `service_management.go` | no audit at all | ⬜ Todo |
| 16 | `internal/oauth/handler_signing_key.go` | key rotate/retire/compromise unaudited | ⬜ Todo |
| 17 | `internal/platform/security/security.go:139` + 16 callers (`internal/authn/handler_*.go`, `service_*.go`, `platform/middleware/{rate_limit,security_middleware,csrf}.go`) | fourth channel, slog-only `LogSecurityEvent` (69 calls) | ⬜ Todo |

## How to enforce going forward
- An arch test that fails if any `handler_*.go` references `auditlog.` (audit belongs to services).
- A table-driven "audit inventory" test per service. Every exported mutating method (`Create|Update|Delete|Set*|Rotate*|…`) must call the auditor mock once.
- Constructors return an error when `Auditor` is nil (R15), so a forgotten wiring fails at boot rather than silently.

## Related
PLT-013 (the coverage gaps themselves), PLT-014 (what goes into audit payloads), ARC-001, ARC-003, ARC-012

## Fix 2026-11-28
Not touched. The smallest next step is to fold the 19 identical handler `logAudit` bodies into one `auditlog` helper.

## Fix 2026-11-28
Commit bc67e1fd. `auditlog.Record(r, logger, …)` is the one handler write path. The 19 `logAudit` methods (iam ×5, client, tenant ×2, user ×7, invite, idp ×3, federation) delegate to it. Call sites and recorded fields are unchanged. Test: `TestRecord` (fields passed through, nil logger, failed write).

## Fix 2026-11-28 (follow-up)
Not changed in this pass. Note for the next pass: rows 12–16 (branding, notifier, webhook, event, signing keys) and row 11 over REST are now covered by `auditlog.Backstop` (PLT-013) with a floor row (who, tenant, route, status). What is left is a detailed row per action (changes JSON), audit as a required service dependency, and `LogSecurityEvent`.

## Fix 2026-12-05
Commit 56e18231. Enforcement only; no audit path moved.
- New `tests/arch` rule `TestHandlersDoNotWriteAudit`: a `handler_*.go` outside `internal/auditlog` may not import `internal/auditlog`. The 21 files that still do (iam ×5, client, tenant ×2, user ×7, invite, idp ×3, federation, mfa) are the allow-list, which may only shrink as each domain moves its audit row into the service.
- Row 8 was already guarded: `internal/server/handlers_test.go` fails when a handler with an audit logger field is left unwired.
- Why not more: moving audit into services means a required `Auditor` constructor argument on ~20 services plus a typed `Change` design; that is one decision (the Change shape, redaction) and then ARC-012-sized constructor churn. Rows 12–16 already have a floor row through `auditlog.Backstop` (PLT-013).

**Tests:** tests/arch.

**DB:** none
