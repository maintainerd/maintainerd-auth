# UIX-255: Accepting an invitation in the identity app always fails: the page registers with the email address as the username and the server answers 500

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-60) |
| Mode | Both |
| Component | `web/identity/src/hooks/useAuth.ts:210-213` (`authRegisterInvite({ username: email, password }, …)`), `internal/authn` invite registration, `internal/platform/database/migration/029_create_users_table.go:14` (`chk_users_username_no_at`) |
| Standard | The accept page of a valid invitation creates the account |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The Accept your invitation form sends `username: <invited email>`. `users.username` carries `chk_users_username_no_at` (no `@`), so the insert fails and `POST /register/invite` answers 500 "Registration failed". The invitee sees "Registration failed" and cannot get in, whatever the invitation, flow or password.

## Evidence
- C-INV-60: open the mailed link, set a password, accept the terms, Create account: the response is `500 {"error":"Registration failed"}` and the server log reads `violates check constraint "chk_users_username_no_at"`.
- C-INV-64 sends the same signed request with a username that has no `@` and the invitation is accepted, the user created with the flow's roles: the backend path works, the page does not.

## Impact / failure scenario
No invited person can finish registration through the identity app. Invitations, the only way to onboard a tenant owner, are unusable from the UI.

## Recommended fix
Let the backend derive the username when the request has none (local part of the email, made unique), and stop sending the email as a username from the page; or have the page collect a username. Return 400, not 500, for a username that breaks the constraint.

## Acceptance criteria
- [ ] An invitee who sets a password on the accept page gets an account with the invited roles and is sent to the invitation callback.
- [ ] Case C-INV-60 passes without `knownBug`.

## Tests to add
- Identity: `RegisterInviteForm.test.tsx` (no username equal to the email). Go: invite register with no username. Remove the `knownBug('UIX-255', …)` line from C-INV-60.
