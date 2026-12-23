# AUN-029: Starting a passkey assertion for an account with no passkey answers 500

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-MFA-59) |
| Mode | Both |
| Component | `internal/mfa/service_webauthn.go` (`BeginAuthentication`: the library's "no credentials" error is wrapped as `apperror.NewInternal`), `internal/mfa/handler_mfa.go` (`WebAuthnBeginAuthentication`) |
| Standard | A client-state problem is a 4xx, never a 500 (error contract, ARC-007) |
| Found | QA run 2026-12-23, identity MFA lane |

## Summary
`POST /mfa/webauthn/auth/begin` for a user who holds no passkey (but passes the tenant policy check) answers `500 {"error":"Failed to begin WebAuthn authentication"}`. The cause is the user's own state, so it should be a 4xx (400 or 409) naming the problem.

## Evidence
- Case I-MFA-59: a TOTP-only user calls the route with a valid session: status 500.

## Impact / failure scenario
A client that offers "Use passkey" to an account without one gets an opaque server error, and every such call is logged and alerted as a server fault.

## Recommended fix
Check `len(credentials) == 0` before calling the library and return `apperror.NewValidation("No passkey is registered for this account")`.

## Acceptance criteria
- [ ] The route answers a 4xx with a message for an account with no passkey.
- [ ] Case I-MFA-59 passes without `knownBug`.

## Tests to add
- Go: a handler test for the no-credential case. Remove the `knownBug('AUN-029', …)` line from case I-MFA-59 in `web/e2e/tests/identity/mfa/hub.spec.ts`.
