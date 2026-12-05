# AUN-022: A user who must change their password gets a 200 with no session and the identity app ignores it — admin-created users cannot sign in

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed for the backend and for the identity app ignoring the flag; the exact on-screen symptom (generic error after the account fetch fails) is Likely. Open question: which hand-off was intended (see fix) |
| Mode | Both |
| Component | `internal/authn/service_login.go`, `internal/authn/handler_login.go`, `web/identity/src/store/auth/actions.ts`, `internal/user/service_user.go` |
| Standard | OWASP ASVS v4 V2.1.x / V2.5.x (temporary credentials must lead to a change); NIST SP 800-63B §5.1.1.2 |
| Found | Re-audit 2026-11-28 |

## Summary
When `force_password_change` is set, password login returns `200 {"require_password_change": true}` with no tokens and no session. The identity app only knows `mfa_required`: it treats the 200 as success, calls the account endpoint without a session, and fails. No file in `web/identity/src` reads `require_password_change`, and there is no pre-session endpoint that accepts the current password plus a new one. The flag is set by every admin-created user, by the console's "Force password change", by password expiry and by breached-password detection — so all of those users are stuck unless forgot-password works for them.

## Evidence
- Backend: `internal/authn/service_login.go:158-161, 358-360`; `internal/authn/handler_login.go:192-195`.
- Flag set by: admin create with temporary password `internal/user/service_user.go:440-451`; console action `web/console/src/pages/users/details/components/UserHeader.tsx:214-284`; expiry `service_login.go:620-635`; breach check `service_login.go:1410-1424`.
- Identity app: `web/identity/src/store/auth/actions.ts:50-70` checks only `mfa_required` then `fetchAccount()`; `grep -r require_password_change web/identity/src` → nothing.
- The only change-password endpoint needs a session (`internal/user/service_account.go` ChangePassword, `:562` clears the flag).

## Impact / failure scenario
An admin creates a user with a temporary password and sends it to them. The user signs in and sees a login error. The same happens to anyone whose password expired, whom an admin forced to rotate, or whose password appeared in a breach list. Recovery depends on the user guessing to use forgot-password and on email being configured.

## Root cause
The backend half of "must change password" was built (no session before the change) without the hand-off the client needs to complete it.

## Recommended fix
Decide the intended hand-off (open question), then make backend and UI agree:
- (a) return a short-lived, single-purpose password-change ticket with the flag and add a public endpoint that accepts ticket + new password (policy and history checks as reset), then continues the login (MFA if enrolled); or
- (b) have the identity app route the user to forgot-password with a clear message.
Either keeps today's rule that no session is issued before the change, and keeps the flag's existing setters.

## Acceptance criteria
- [ ] An admin-created user can sign in with the temporary password and is guided to set a new one, ending signed in (or at MFA).
- [ ] Expired and breached-password users get the same path with an explanation.
- [ ] No access/refresh credential is issued before the change.

## Tests to add
- `internal/authn/handler_login_test.go`: forced-change response shape.
- `web/identity` login thunk test: `require_password_change` routes to the change screen instead of `fetchAccount`.

## Related
- AUN-008 — mentions keeping `require_password_change` in the redacted body.
- AUN-007 — registration session issuance rules.

## Fix 2026-11-28
- Backend (`internal/authn/service_login.go`, `types.go`): a forced-change login still issues no session or credential, but now mints a 10-minute password-reset ticket (same `user_tokens` row type, hashed, as forgot-password) and returns it as `password_change_params` (`client_id`, `token`, `expires`, `sig`), signed exactly like an emailed reset link. The client finishes the change through the existing public `/reset-password` endpoint, so policy, history, flag clear and session revocation are reused; no new endpoint.
- Identity app: `loginAsync` returns `passwordChangeRequired` + params instead of calling `fetchAccount`; `LoginForm` shows the new `LoginPasswordChangeStep` (explains temporary/expired/forced/breached), calls `/reset-password` with the ticket, then signs in again with the new password, so the normal MFA step and post-login routing apply.
- Preserved: no session before the change; every existing setter of `force_password_change`; the emailed reset flow.
- Tests: `TestLoginPublic_ForcePasswordChange_IssuesResetTicket` (failed before the fix: no params); `web/identity/src/store/auth/loginPasswordChange.test.ts` (written, NOT run: npm/vitest not allowed and `web/identity/node_modules` is empty, so no type-check either).
- Order (lead review): password → MFA (when the user has a factor or the tenant requires one, via the existing login-MFA challenge) → forced change → sign in. `LoginPublic` now runs the MFA challenge before the forced-change check, so a password-only caller of an MFA user gets the challenge, never a ticket. `CompleteMFALogin` issues the ticket (no tokens) after the factor succeeds for a flagged user on a password-login challenge (`primary_amr` empty). Magic-link and SMS challenges are unchanged. `mfaLoginVerify` returns it as "Password change required" with no cookies. The identity app shows the change step after the MFA step (`completeMFALoginAsync` → `LoginForm`).
- Extra tests: `TestLoginPublic_ForcePasswordChange_MFAUserGetsChallengeNotTicket` and `TestCompleteMFALogin_ForcePasswordChange_IssuesTicketNotTokens` (both failed before the reorder), `TestLoginHandler_MFALoginVerifyPublic_PasswordChangeRequired` (failed without the handler branch, overlay run), plus a `completeMFALoginAsync` case in the same frontend test file (not run).
- UX cost: an MFA user enters a second factor twice, once before the change and once on the sign-in that follows.
