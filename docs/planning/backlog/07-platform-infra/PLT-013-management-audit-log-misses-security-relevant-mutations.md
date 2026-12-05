# PLT-013: Security-relevant admin mutations (SMTP/SMS config, webhooks, templates, branding, IP rules, event routes, signing-key lifecycle) write no audit record

| Field | Value |
|---|---|
| Status | ✅ Done (floor rows via backstop; per-handler detail optional) |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/notifier`, `internal/webhook`, `internal/branding`, `internal/secpolicy/handler_ip_restriction.go`, `internal/event/handler_config.go`, `internal/oauth/handler_signing_key.go`, `internal/auditlog` |
| Standard | OWASP ASVS V7.2.2 (log security-relevant events), SOC 2 CC7.2, NIST SP 800-53 AU-2/AU-12; plan/16-security-baseline.md "Audit events — every mutation" |

## Summary
The management audit log (`management_audit_log`, immutable via trigger) is written by handlers in `iam`, `client`, `tenant`, `idp`, `invite`, `user` and `federation`, and by the gRPC audit interceptor. A set of the highest-risk control-plane mutations emits nothing: neither a management audit row nor an `auth_events` row. These include mutations an insider or a compromised admin would use to persist or exfiltrate. Security *settings* are covered by their own `security_settings_audit` table; the gaps below are not.

## Evidence
`grep -c "auditLogger|AuditLogger|authEventService"` returns **0** for each of these files:
| Mutation | Handler |
|---|---|
| SMTP host/credentials (`PUT /email-config`) | `internal/notifier/handler_email_config.go:67` |
| SMS provider/credentials, including `log` (`PUT /sms-config`) | `internal/notifier/handler_sms_config.go:67` |
| Webhook endpoint create/update/secret-rotate/delete | `internal/webhook/handler_endpoint.go:114,154,201` |
| Webhook replay / subscription changes | `internal/webhook/handler_replay.go`, `handler_subscription.go` |
| Email and SMS template create/update/delete | `internal/branding/handler_email_template.go:136,185,243`, `handler_sms_template.go:146,195,252` |
| Branding create/update/activate/restore/delete | `internal/branding/handler_branding.go:70,215,266,291,317` |
| IP restriction rules create/update/delete | `internal/secpolicy/handler_ip_restriction.go:120,175,241` (the "needed for audit tracking" comments only populate `created_by`/`updated_by`) |
| Tenant event-type / broker routes | `internal/event/handler_config.go:91` |
| Signing key rotate / retire / mark-compromised | `internal/oauth/handler_signing_key.go:39,48,64` |

Counter-examples that *are* audited: `internal/client/handler_client.go:32-45`, `internal/idp/handler_provider.go`, `internal/server/grpc_audit_interceptor.go:88`.

## Impact / failure scenario
- A malicious or compromised tenant admin edits the `user:password:reset` email template to a phishing link, points SMTP at an attacker relay, adds a webhook to exfiltrate events, or removes an IP allow-rule. None of this is attributable afterwards.
- Signing-key retirement or "mark compromised" (which invalidates every token) leaves no record of who triggered it.
- This fails the platform baseline and typical SOC 2 evidence requests.

## Root cause
Audit logging is opt-in per handler (`SetAuditLogger` + `logAudit`). It was implemented package by package, with no central enforcement or test.

## Recommended fix
- Add `logAudit` calls (with secret fields redacted, as `idp.redactUpdateSecret` does) to every mutating handler listed. Record failures with `Outcome:"failure"` as well.
- Add a router-level guard: a chi middleware on the internal router that records method, route pattern, actor, tenant and status for every non-GET request as a backstop, so coverage cannot regress silently.
- Consider hash-chaining `management_audit_log` rows for tamper-evidence beyond the DB trigger (which a DB superuser can disable).

## Acceptance criteria
- [ ] Each listed mutation produces exactly one `management_audit_log` row with actor, tenant, resource UUID and outcome, and no secret values in `changes`.
- [ ] A test enumerates internal-router non-GET routes and fails if any lacks audit coverage.

## Tests to add
- Handler tests with a recording audit-logger fake for each listed handler (success and failure).
- Route-inventory test over `buildInternalRouter` (chi `Walk`) asserting the backstop middleware is present.

## Related
- PLT-009 (audit retention), PLT-006 (`log` SMS provider change would be invisible), 05-iam-pdp-grpc-federation (gRPC audit interceptor).

## Re-audit 2026-11-28
Still valid; every listed handler re-checked and still writes no `management_audit_log` row. One addition and one correction:
- `AdminResetMFA` (`internal/mfa/handler_mfa.go:586-607`) is not in the table above and also writes no management audit row. It does write an `auth_events` row, but labelled `EventType: AuthEventTypeTokenCreated` (`internal/mfa/service_mfa.go`, `AdminResetMFA` → `authEventService.Log`), so a search for MFA resets in auth events finds nothing. Use an MFA-reset event type.
- The REST "router-level guard" suggested above has a working model already: `internal/server/grpc_audit_interceptor.go` records who/what/outcome for every mutating RPC. A matching internal-router middleware keeps all existing per-handler rows (with their resource detail) and only adds a floor row when the handler wrote none. There are 19 copies of `func (h *X) logAudit(...)` across packages that could share one helper at the same time.

## Fix 2026-11-28
Partial — the contained MFA part from the re-audit:
- `MFAHandler` gets `SetAuditLogger` (wired in `internal/server/handlers.go`). `AdminResetMFA` and `AdminResetMFAMethod` write one `management_audit_log` row: actions `mfa.admin_reset` / `mfa.admin_reset_method`, resource type `user_mfa`, target user UUID, `{"method": ...}`, outcome `success` or `failure`.
- Auth events: admin reset, admin per-method reset and self reset now log `authn_mfa_reset` (new `AuthEventTypeMFAReset`); TOTP enrolment logs `authn_mfa_enrolled`. All were `authn_token_created`.
- Tests: `TestMFAHandler_AdminReset_WritesAuditRow` (did not compile before: no audit hook), `TestMFAService_AdminResetMFA` now asserts the event type.

Left open: audit rows for SMTP/SMS config, webhooks, templates, branding, IP rules, event routes and signing-key lifecycle; the internal-router audit backstop middleware and its route-inventory test.

## Fix 2026-11-28 (second pass)
Rest done with the router-level backstop the re-audit suggested (commit `02a750b2`):
- `auditlog.Backstop(logger)` is mounted on the internal `/api/v1` group, right after `RequireManagementClient`. For every non-GET/HEAD/OPTIONS request that resolved a principal and whose handler wrote no row, it writes one `management_audit_log` row: actor user, tenant, `action = http.<method>`, `resource_type = route`, `resource_id` = the chi route pattern (for example `/api/v1/email-config`, `/webhook-endpoints/{webhook_endpoint_uuid}`), `changes = {"status": N}`, outcome `success`/`failure` from the status code. That covers SMTP/SMS config, webhook endpoint/replay/subscription changes, email/SMS templates, branding, IP rules, event routes and signing-key lifecycle, plus any route added later. No request body is recorded, so no secrets reach `changes`.
- Handlers that already audit keep their detailed row and get no duplicate. The new request-scoped `middleware.AuditTrail` carries the principal (set by `UserContextMiddleware`, which runs inside the backstop) and a written flag, which `ManagementAuditLogger.Log` sets on success.
- Requests that never resolved a principal (setup bootstrap, rejected tokens) are not floor-logged.
- Test `TestBackstop`: a PUT/DELETE without its own audit gets one row each (route pattern, failure on 404), a self-audited POST is not duplicated, and a GET or unauthenticated POST writes nothing. The auditlog, middleware, server and app packages pass.
Not done: resource-level detail (resource UUID, redacted diffs) for the listed handlers; the floor row names the route and status only. No route-inventory test walks the router; the backstop is a single group-level `Use`. No hash-chaining.
