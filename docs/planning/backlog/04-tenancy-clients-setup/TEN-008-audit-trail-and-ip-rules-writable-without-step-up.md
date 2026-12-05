# TEN-008: The auth-event audit trail can be switched off or truncated, and IP allow/deny rules changed, without step-up; the orchestrator's default policy can also switch off any tenant's trail, against the policy's own stated intent

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both (orchestrator path: Ecosystem) |
| Component | `internal/tenant/routes.go` (`/tenant-settings/audit`), `internal/secpolicy/routes.go` (`/ip-restriction-rules`), `internal/authevent/service_event.go`, `internal/setup/seeder/013_control_actions.go`, `internal/server/grpc_permissions.go`, `internal/tenant/handler_setting_grpc.go` |
| Standard | OWASP ASVS 5.0 V16 (security logging; protection of logs), V8 (authorization of sensitive operations); SOC 2 CC7.2 |

## Summary
Every `/security-settings/*` write requires an `acr=2` step-up, because "a stolen acr=1 admin session" must not be able to disarm defences. Two sibling controls do not:
- `PUT /tenant-settings/audit`. With `enabled:false` it stops persisting every auth event for the tenant (logins, lockouts, admin changes). `log_level:"critical"` drops everything below critical, and `retention_days:1` purges history on the next retention run.
- `/ip-restriction-rules` create/update/delete/status.

The same audit-config write is exposed over gRPC under `tenant-setting:update`. The default control policy grants core `tenant-setting:*`, while explicitly saying the evidence trail is withheld from the orchestrator.

## Evidence
`internal/secpolicy/routes.go:72-73` (and every sibling to `:109`) — step-up on security settings:
```go
r.With(middleware.PermissionMiddleware([]string{"security-setting:update"}), middleware.RequireStepUp).
	Put("/mfa", securitySettingHandler.UpdateMFAConfig)
```
`internal/secpolicy/routes.go:31-45` — IP rule writes with permission only, no `RequireStepUp`.

`internal/tenant/routes.go:125-126` — `Put("/audit", …)` with `tenant-setting:update` only.

`internal/authevent/service_event.go:143-147` — the config switches persistence off:
```go
cfg := s.getAuditConfig(ctx, input.TenantID)
if !cfg.Enabled || !cfg.allowsEvent(input.EventType) || !cfg.allowsSeverity(input.Severity) {
	span.SetStatus(codes.Ok, "auth event skipped by audit_config")
	return
}
```
`internal/setup/seeder/013_control_actions.go:22-24` vs `:35-36`:
> "audit:read, auth_event:* — the evidence trail. Withheld together with the defences so an attacker who reaches the orchestrator cannot lower the controls and then erase the record of having done so."

…but `"tenant-setting:*"` is granted, and `internal/server/grpc_permissions.go:131` maps gRPC `UpdateAuditConfig` to `tenant-setting:update`. `internal/tenant/handler_setting_grpc.go:34-41` lets a system-tenant principal target any tenant.

## Impact / failure scenario
- A stolen `acr=1` admin session (the threat step-up exists for) turns off auth-event logging, or sets retention to 1 day, and then acts unobserved. It can also delete the tenant's IP allow-list, or add `deny <admin IP>` to lock out legitimate admins (TEN-001 limits how much the allow-list protects, but the admin-plane intent is the same).
- A compromised orchestrator credential can silence auth-event logging across every tenant. The management audit log still records the config change itself, which mitigates partly.

## Root cause
Step-up was applied per router (`/security-settings`), not per security-relevant setting. The audit config was classified as "operational" for the gRPC boundary, although it controls the security evidence trail.

## Recommended fix
- Add `middleware.RequireStepUp` to `PUT /tenant-settings/audit` and to all IP-restriction-rule writes.
- Treat `audit_config` as a security setting at the gRPC boundary. Either drop `UpdateAuditConfig` from the orchestrator surface, or split `tenant-setting:*` into `tenant-setting:operational:*` (rate limit, maintenance) and an audit permission withheld from `DefaultControlActions`.
- Optionally enforce floors: `retention_days` ≥ a deployment minimum, and `enabled:false` allowed only when the deployment permits it.

## Acceptance criteria
- [ ] `PUT /tenant-settings/audit` and IP-rule writes return 403 `step_up_required` for an `acr=1` session.
- [ ] A service principal with the default control policy cannot change any tenant's audit config over gRPC.
- [ ] `TestControlPolicyCoversEveryCoreProvisioningMethod` (or a new test) asserts the evidence-trail exclusion holds for `UpdateAuditConfig`.

## Tests to add
- Route tests for the step-up middleware on the audit and IP-rule writes.
- gRPC interceptor test: default control policy → `UpdateAuditConfig` denied.

## Related
TEN-001 (IP allow-list host-keyed), TEN-021 (IP rule validation mismatch). IAM/gRPC area: control-policy coverage. Platform area: auth-event retention runner.

## Re-audit 2026-11-28
Still valid (`internal/tenant/routes.go:117-131`). Other writes in area 04 that also lack `RequireStepUp`, while lower-risk siblings have it (`internal/client/routes.go:35-36,56-63`; `internal/tenant/routes.go:58-96`):
- `POST /clients` (`internal/client/routes.go:43-44`): creates a confidential client and returns its plaintext secret, but `rotate-secret` on an existing client needs step-up.
- `PUT /tenant-settings/maintenance` and `/rate-limit` (`internal/tenant/routes.go:120-131`): maintenance mode can lock the tenant out.
- Branding, email-template and SMS-template writes (`internal/branding/routes.go:24-33,60-63,83-85`); templates set the password-reset and invite email text.
- `DELETE /invite/{invite_uuid}` (`internal/invite/routes.go`), while send/resend are gated.
Fix direction: same as above. Keep all current gates; add `RequireStepUp` to client create and to maintenance/rate-limit; owner decides for branding/templates and invite revoke.

## Fix 2026-11-28
Commit 8efa5df4. Added `middleware.RequireStepUp` to `PUT /tenant-settings/audit`, `/maintenance` and `/rate-limit` (`internal/tenant/routes.go`), to every `/ip-restriction-rules` write (POST, PUT, DELETE, PATCH status; `internal/secpolicy/routes.go`) and to `POST /clients` (`internal/client/routes.go`; it returns the plaintext secret, like rotate-secret). gRPC `TenantSettingService/UpdateAuditConfig` joins `grpcStepUpMethods`, so an M2M token (core) can no longer switch off or purge the audit trail. Rate-limit and maintenance stay on the orchestrator surface. Reads are not gated. The console's API client already answers 403 `step_up_required` with the step-up dialog and retries.
- Tests: `TestTenantSettingRoute_WritesRequireStepUp`, `TestIPRestrictionRuleMutationsRequireStepUp`, `TestClientRoute_CreateRequiresStepUp`, `TestGRPCStepUp_AuditConfigWrite`. All fail without the fix.
- Left for the owner (re-audit list): branding, email/SMS template writes and `DELETE /invite/{uuid}` stay ungated. Retention/enable floors are not enforced.
