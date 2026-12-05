# AUN-020: First-party refresh keeps working after the client is disabled

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Consistency |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_refresh.go` |
| Standard | RFC 6749 §6 (refresh must re-check the client); OWASP ASVS v4 V3.3 |
| Found | Re-audit 2026-11-28 |

## Summary
Every interactive entry point (password login, MFA completion, magic link, SMS login) refuses a client whose `status` is not active. `/api/v1/refresh-token` only checks that the client row exists, so disabling a client does not stop its live sessions from rotating refresh credentials until the session or refresh credential expires.

## Evidence
- Refresh: `internal/authn/service_refresh.go:107-117` — `if client == nil { … }`, no status check.
- Login: `internal/authn/service_login.go:285-298` (`client.Status != shared.StatusActive` → 401). MFA: `service_login.go:1219-1223`. SMS: `service_sms_login.go:208-213`.

## Impact / failure scenario
An operator disables a compromised or retired application; its users (or a thief holding its refresh credential) keep getting fresh access tokens for up to the refresh lifetime.

## Root cause
The refresh path was hardened for user status but not for client status.

## Recommended fix
Add the same `client.Status != shared.StatusActive` → 401 check after the client lookup. Keeps rotation, reuse detection and session binding unchanged. Open question for the OAuth area: confirm `/oauth/token` refresh applies the same rule so both paths agree.

## Acceptance criteria
- [ ] Refresh for a disabled client returns 401 and clears cookies for cookie clients.

## Tests to add
- `internal/authn/service_refresh_test.go`: inactive client → unauthorized.

## Related
- OAU-035 — consent path skips a client re-check.

## Fix 2026-11-28
- `service_refresh.go`: after the client lookup, a client whose status is not active returns 401 `client is not active`. The handler already clears cookies for cookie clients on a 401.
- Preserved: rotation, reuse detection, session binding.
- Test: `TestRefreshToken/inactive_client_is_rejected` (failed before the fix).
- Open: `/oauth/token` refresh is in the OAuth area and was not checked here.
