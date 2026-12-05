# HYG-004: Twelve auth-event types are declared but never written, including failed client authentication

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt · Audit coverage |
| Severity | Low |
| Confidence | Confirmed that the 12 constants and their string values have no use outside the constants file (Go, both web apps, docs). `Likely` that failed OAuth client authentication is not audited anywhere: `internal/oauth/authentication.go` has no `authEventService`/`slog` call; handler-level logging was not fully traced. |
| Mode | Both |
| Component | `internal/authevent/service_event_constants.go`, `internal/oauth/authentication.go`, `docs/features/audit-logging.md` |
| Standard | OWASP Logging Vocabulary; OWASP ASVS V7.2.1 (log authentication failures); PCI DSS 10.2 |
| Found | Re-audit 2026-11-28 |

## Summary
`service_event_constants.go` reads like a complete OWASP-vocabulary event list, and `docs/features/audit-logging.md` describes the trail as covering "authn/authz/session/user/system" events. Twelve of the 45 declared types are never emitted. A reviewer reading the list (for SOC 2/PCI evidence, or to configure the per-tenant `event_types` allowlist) assumes these events exist. The most important one is `authn_oauth_client_auth_fail`: only the success case of client authentication is logged.

## Evidence
Declared, never used (`internal/authevent/service_event_constants.go`):
- `:32` `authn_login_fail_max`, `:34` `authn_login_successafterfail`
- `:38` `authn_token_revoked`, `:40` `authn_token_delete`
- `:51` `authn_oauth_client_auth_fail`
- `:70` `session_created`, `:71` `session_renewed`, `:73` `session_use_after_expire`
- `:80` `user_archived`
- `:91` `sys_startup`, `:92` `sys_shutdown`, `:93` `sys_crash`

Grep for each constant and each string value: one hit (its definition) in Go; zero in `web/console/src`, `web/identity/src`, `docs/`.

Client auth: the success event is written at `internal/oauth/service_token.go:656-666` (`AuthEventTypeOAuthClientAuth`, `Result: Success`). `internal/oauth/authentication.go:20` (`authenticateOAuthClient`) and `:144` return `invalid_client` without any audit call, and all ten callers return the error straight away with no `authEventService.Log` (`internal/oauth/service_token.go:143,365,580,684,797`, `service_token_exchange.go:90`, `service_device.go:97,281`, `service_ciba.go:89`).

Docs: `docs/features/audit-logging.md:3,19` ("login/token/consent/session events, OWASP Logging Vocabulary"; "authn/authz/session/user/system").

## Impact / failure scenario
A brute-force against a confidential client's secret leaves no auth-event trail. An auditor or tenant admin enables `session_created` in the allowlist and receives nothing, with no error.

## Root cause
The constant list was copied from the OWASP vocabulary up front; emit sites were added only for some.

## Recommended fix
Decide per constant (owner: AUN/PLT):
1. Emit `authn_oauth_client_auth_fail` where `authenticateOAuthClient` returns `invalid_client` (tenant from the client row when found; no secret material in the description). This is the one with security value.
2. For the rest, either emit at the obvious site (`session_created` at session insert, `user_archived` at archive) or delete the constant.
3. Add a "Emitted events" table to `docs/features/audit-logging.md` generated from the constants that have emit sites.
Preserves all events that are emitted today and their string values.

## Acceptance criteria
- [ ] Every constant in `service_event_constants.go` has at least one emit site, or is removed.
- [ ] A failed client authentication at `/oauth/token`, `/oauth/revoke`, `/oauth/introspect`, device and CIBA writes one auth event with `Result: failure`.

## Tests to add
- Unit test in `internal/oauth`: wrong client secret → `authEventService.Log` called once with `authn_oauth_client_auth_fail`.
- A source-scan test: every `AuthEventType*` constant is referenced outside the constants file.

## Related
PLT-013 (management audit log gaps), ARC-002 (audit recorded four ways), ARC-018 (dead code), ARC-019 (two event-name vocabularies)

## Fix 2026-11-28
- `internal/oauth/authentication.go`: `authenticateOAuthClient(ctx, db, events, creds)` now logs `authn_oauth_client_auth_fail` (category AUTHN, WARN, `failure`, tenant = the client's tenant, IP/UA from context, `error_reason` = the OAuth error description, no secret material) whenever a known client fails authentication. The credential checks moved unchanged into `verifyOAuthClientCredential`. All 10 production callers (token: code, refresh, client_credentials, revoke, introspect; token exchange; device ×2; CIBA ×2) pass `s.authEventService`, so every endpoint is covered from one place. An unknown `client_id` has no tenant row, so it is not stored (still rate-limited per IP). The success event `authn_oauth_client_auth` is unchanged.
- `internal/authevent/service_event_constants.go`: removed the 11 types nothing emits (`authn_login_fail_max`, `authn_login_successafterfail`, `authn_token_revoked`, `authn_token_delete`, `session_created`, `session_renewed`, `session_use_after_expire`, `user_archived`, `sys_startup`, `sys_shutdown`, `sys_crash`). No string was referenced in Go, either SPA, the docs, the SDKs or core. The tenant `event_types` allowlist takes free strings, so stored configs keep working.
- `docs/features/audit-logging.md`: notes that every declared type has an emit site, and documents the client-auth success/failure events.
- Tests: `TestAuthenticateClient/secret_basic_—_invalid_secret` (`internal/oauth/service_token_test.go`) asserts exactly one failure event in tenant 1 — failed with the logging disabled via `-overlay`. `TestAuthEventConstants` updated. `go test` on `./internal/oauth`, `./internal/authevent`, `./internal/app` → ok.
- Not added: the source-scan test (every constant referenced outside its file).
