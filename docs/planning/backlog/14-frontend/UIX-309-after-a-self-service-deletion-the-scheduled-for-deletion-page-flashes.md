# UIX-309: After a self-service deletion the "scheduled for deletion" page flashes and the browser ends on the sign-in page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-DEL-18; 8 of 8 runs) |
| Mode | Both |
| Component | `web/identity/src/pages/account/delete/DeleteAccountPage.tsx:36-47` (`logout()` then `navigate(ACCOUNT_DELETION_SCHEDULED_ROUTE, { replace: true })`), `web/identity/src/hooks/useAuth.ts:232-238` (`logout` → `endSession`) |
| Standard | The user is told what happened (docs/qa/README.md case A: the UI confirms the write) |
| Found | QA run 2026-12-23, identity Sessions and Account deletion lane |

## Summary
`DELETE /account` succeeds and the account is disabled, but the page that tells the person when the account is erased and that an email with a cancel link was sent never stays on screen: the navigation sequence is `/account/delete` → `/account/deletion/scheduled?on=…` → `/login`. The sign-in page replaces it at once, so the person only sees the sign-in form with no sign of what they just did.

## Evidence
- Navigation log of a deletion: `DELETE 200 /account`, `GET 401 /user-settings`, `POST 200 /logout`, then the document URLs `…/account/deletion/scheduled?on=2027-01-06T04:51:04Z`, `…/login`.
- Reloading `/account/deletion/scheduled?on=…` while signed out stays on the page (I-DEL-19 passes), so the redirect is triggered by the session teardown (the 401 on `/user-settings` or the auth-state change after `logout()`), not by the route.

## Impact / failure scenario
A person who confirms the deletion sees no confirmation, does not learn the grace period or that the cancel link was emailed, and may repeat the flow or think nothing happened. The irreversible-looking action ends without feedback.

## Recommended fix
Navigate to the scheduled page first (or mark it a signed-out route that the auth guard does not redirect), and clear the local session state without triggering the guard's redirect. Keep `?on=` in the URL.

## Acceptance criteria
- [x] After "Yes, delete my account" the scheduled page stays on screen, also after a reload.
- [x] Case I-DEL-18 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-309', …)` line from I-DEL-18 (`web/e2e/tests/identity/account-deletion/delete.spec.ts`).

## Fix 2026-12-26

I-DEL-18 failed once in CI, on the same symptom. The router applies a move as a React transition, which keeps the old page until the new page's code has loaded. On a slow connection the sign-out finished first, and the old page's guard sent the person to `/login`. The move now uses `flushSync`, so it takes effect before the sign-out starts. Case I-DEL-21 delays that code by two seconds: it failed every time before the fix.
