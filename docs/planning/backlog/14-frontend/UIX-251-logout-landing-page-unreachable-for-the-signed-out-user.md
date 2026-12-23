# UIX-251: The /logout landing needs a session, so the person who just signed out is bounced to /login and loses the client

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/app/routes.tsx:166-170` (`/logout` under `access: 'session'`), `web/identity/src/pages/logout/LogoutPage.tsx` |
| Standard | Sign-out ends on the signed-out page (docs/qa/README.md case A) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
RP-initiated logout (and the registered default `post_logout_redirect_uri`) ends on `/logout`. That route requires an authenticated session, which the logout has just ended, so the guard redirects to `/login` with the query dropped. The "signed out / Sign in again" page, with the client kept, is only ever shown for the refused variant (`?error=`), which needs the session to still exist.

## Evidence
- Case I-OUT-16: confirm page → Sign out → URL is `/login`, never `/logout`; the `client_id` is gone.
- Case I-OUT-05: a signed-out `end_session` ends on `/login` as well.

## Impact / failure scenario
The signed-out confirmation and its "Sign in again" button are dead code; the person gets no confirmation that the sign-out happened and the app they came from is forgotten.

## Recommended fix
Make `/logout` an open route (it must render for guests and, for the refused variant, signed-in users) and keep `client_id` on the sign-in link.

## Acceptance criteria
- [ ] `/logout` renders for a signed-out browser with "Sign in again" leading to `/login?client_id=…`.
- [ ] Case I-OUT-16 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-251', …)` from I-OUT-16 in `web/e2e/tests/identity/logout/logout.spec.ts`.
