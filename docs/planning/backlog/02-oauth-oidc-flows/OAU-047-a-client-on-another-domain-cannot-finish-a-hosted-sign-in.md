# OAU-047: A client on another domain cannot finish a hosted sign-in

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced on v0.2.0 with an app on its own domain, 2026-12-27) |
| Mode | Both |
| Component | `internal/authn/session_client.go`, every hosted sign-in |

## Summary
An app on another registrable domain than the deployment sent its user to the hosted login, the password was accepted, and the user was back on the login page. Apps on the deployment's own domain worked, which is all the browser suite and the demo used. UIX-118 had recorded the fault on 2026-12-05 without a ticket of its own.

The sign-in opened the browser session for the app's client. The login page then reads `/account`, and `RequireFirstPartyClient` refuses a token of a third-party client (ADR 0001).

## Acceptance criteria
- [x] Password, TOTP, SMS, forced password change, consent and sign-up end back at an app on another domain.
- [x] The same session signs the user in to the next app and opens the account pages.
- [x] A token returned in the body for a third-party client still cannot read the account.

## Fix 2026-12-27
- A browser sign-in (cookie delivery) for a registered app opens the session of the tenant's hosted login client; the app gets its own tokens from the code exchange. The app's client still decides the checks, the second factor, the providers and the branding. Invitations already worked this way (C-INV-60).
- Covers password, MFA, SMS, magic link, recovery code, forced password change and sign-up.
- Tests: `internal/authn/session_client_test.go`, `tests/e2e/cross_site_test.go` (`TestCrossSiteSPA_HostedSignIn`), `web/e2e/tests/identity/other-domain.spec.ts`, `sms.spec.ts`.
