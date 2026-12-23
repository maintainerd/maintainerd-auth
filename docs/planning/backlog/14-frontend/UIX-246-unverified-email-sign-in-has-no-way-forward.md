# UIX-246: Signing in with an unverified email stays on the form with "email is not verified" and never reaches the verification step

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/pages/login/components/LoginForm.tsx:251` (`failure.code === 'email_not_verified'`), `web/identity/src/hooks/useAuth.ts` (`rejection`), `internal/authn/service_login.go:191` |
| Standard | Account recovery paths lead somewhere (docs/qa/README.md case H) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The login service answers 401 with `code: "email_not_verified"`. `LoginForm` is written to send that case to `/email-verification`, but it never fires: the person stays on the sign-in form with the raw server sentence "email is not verified" and no link to verify or resend.

## Evidence
- Case I-LGN-16: API-registered account in a tenant that requires verification, sign in with the right password → alert "email is not verified", URL stays `/login` (the network shows one `POST /login` 401 and no navigation).
- The API body carries the code (`{"error":"email is not verified","code":"email_not_verified"}`), so the code is lost between the response and the form.

## Impact / failure scenario
Everybody who signs up and closes the verification page before entering the code is locked out of the product by a message with no next step.

## Recommended fix
Find where the error code is dropped (the interceptor or `authLogin`) and keep it, so the branch at `LoginForm.tsx:251` runs: store the address and go to `/email-verification` with the flow query.

## Acceptance criteria
- [ ] A sign-in with an unverified email lands on `/email-verification` with the address filled.
- [ ] Case I-LGN-16 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-246', …)` from I-LGN-16 in `web/e2e/tests/identity/sign-in/password.spec.ts`.
