# UIX-101: Forced password change never shows: the auth reducer marks the user signed in with no account, and the route guard redirects away from the login page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; not run) |
| Mode | Both |
| Component | `web/identity/src/store/auth/extra-reducers.ts`, `web/identity/src/utils/postAuthRoute.ts`, `web/identity/src/pages/login/components/LoginForm.tsx`, `web/identity/src/pages/login/components/LoginPasswordChangeStep.tsx` |
| Standard | Auth0 / Keycloak "update password" required action; OWASP ASVS V2.1 |
| Found | Frontend audit 2026-12-03 |

## Summary
AUN-022 (`d9d109df`) made login answer `require_password_change` with a signed reset ticket and **no session**, deferred until after MFA. The thunks return that payload correctly, but the reducers treat it as a completed login: `isAuthenticated = true`, `account = null`. The route guard re-renders before `LoginForm` can show the password step and sends the browser to `/register/profile`. The user lands on a "create your profile" page with no session; every call there fails.

When the step does work (it cannot today), the user then signs in again with the new password and is asked for MFA a second time.

## Evidence
Only the MFA case returns early (`store/auth/extra-reducers.ts:44-53`):
```ts
.addCase(loginAsync.fulfilled, (state, action) => {
  ...
  if (action.payload.mfaRequired) {
    return
  }
  populateAccount(state, action.payload.data)   // data is null
  setAuthed(state, true)                         // isAuthenticated = true
})
```
`completeMFALoginAsync.fulfilled` (`extra-reducers.ts:64-68`) has no early return at all.

The guard then runs on `/login` (`utils/postAuthRoute.ts:163,193-198`): authenticated, no `prompt=login` → `authenticatedHome`; `resolvePostAuthRoute(null)` is `/register/profile` (`postAuthRoute.ts:77-79`). `LoginForm.tsx:218-224` sets `passwordChange` state on a component that is already unmounting.

After a successful change `LoginForm.tsx:323-327` calls `onSubmit` with the new password → `POST /login` → MFA again.

The AUN-022 test stops at the thunk payload (`store/auth/loginPasswordChange.test.ts`), so the reducer + guard path is untested.

## Impact
Every user whose admin set a temporary password, whose password expired (`max_age_days`) or was found in a breach cannot sign in through the hosted login, on any relying party. Support has to reset them out of band, and the breach-rotation control becomes a lockout.

## Root cause
The thunk result type grew new non-session outcomes (`mfaRequired`, `passwordChangeRequired`) but the reducer infers "signed in" from "fulfilled".

## Recommended fix
1. In both reducers set `setAuthed(true)` only when `action.payload.data` is an account; treat `mfaRequired` and `passwordChangeRequired` as "still anonymous". Better: make the thunk result a discriminated union (`{kind: 'session' | 'mfa' | 'password_change'}`) so the compiler enforces it.
2. Avoid the second MFA: after `/reset-password` with the ticket, call a backend continuation (for example `POST /login/password-change/complete` that consumes the ticket and the already-passed MFA proof bound to the same login transaction) or have the reset ticket carry the "MFA satisfied" fact so the follow-up login does not challenge again. Keycloak runs the required action inside the same login session for this reason.
3. Keep `request_id` / `return_to` through the step (already in the URL) and finish with `finishAuthStep`.
4. Add a hidden `username` input (`autocomplete="username"`, value = identifier) to the change form so password managers update the right entry (UIX-113).

## Acceptance criteria
- [ ] Password login with `require_password_change` shows "Set a new password" and stays on `/login`.
- [ ] MFA login that answers `require_password_change` after the second factor shows the same step.
- [ ] After setting the password the user reaches the relying party (or the account page) without a second MFA prompt.
- [ ] No state where `isAuthenticated` is true and `account` is null.

## Tests to add
- Reducer test: `loginAsync.fulfilled` / `completeMFALoginAsync.fulfilled` with `passwordChangeRequired` leave `status: 'anonymous'`.
- `LoginForm` integration test with the real store + `RouteGuard`: password change step renders, then continues with `request_id`.

## Related
AUN-022, UIX-113, UIX-118.

## Fix 2026-12-03
Root cause: `loginAsync.fulfilled` / `completeMFALoginAsync.fulfilled` set `isAuthenticated=true` for any fulfilled payload, including the session-less `require_password_change` answer, so `RouteGuard` redirected `/login` to `/register/profile` before the change step rendered. After a change the SPA re-ran `POST /login`, so an MFA user was challenged twice.

Changes:
- SPA `store/auth/extra-reducers.ts`: both login reducers return early when the payload has no account (MFA pending or forced change): no state where `isAuthenticated` is true and `account` is null.
- Backend: the login-issued change ticket now carries a signed `amr` parameter (the factors already proven: `pwd`, or the verified MFA amr after `/login/mfa/verify`). New public route `POST /login/password-change` (`ResetPasswordHandler.PasswordChangeLoginPublic`, same middleware chain as `/reset-password`) sets the password through the unchanged `ResetPassword` service (policy, history, session/refresh/trusted-device revocation), then `LoginService.IssuePasswordChangeSession` issues the session with that amr (acr 2 when MFA was passed, acr 1 otherwise), cookie-delivered. An emailed reset link (no `amr`) is refused with 400 before the password changes. `/reset-password` behaviour is unchanged (handler body moved into a shared `resetFromSignedURL`).
- SPA `LoginPasswordChangeStep` calls the new endpoint with every signed param, refreshes the account and hands it to `finishLogin` → `finishAuthStep` (keeps `request_id`/`return_to`). Hidden `autocomplete="username"` input so password managers update the right entry.
- `docs/openapi.yaml` documents the route; `route_authz.golden` regenerated (one added line, same chain as `/reset-password`).

Tests (each fails without the fix; the SPA ones were run against the reverted reducer):
- Go: `TestPasswordChangeTicket_RecordsProvenFactors`, `TestIssuePasswordChangeSession` (acr 2 / acr 1 / still flagged / inactive), `TestResetPasswordHandler_PasswordChangeLoginPublic` (emailed link refused, cookies set, no bearer in body).
- SPA: `store/auth/loginPasswordChange.test.ts` reducer cases; `pages/login/components/LoginForm.passwordChange.test.tsx` with the real store + `RouteGuard`: the step renders and stays anonymous; MFA → change → `/login-success?request_id=req-1` with one login and one MFA call.
