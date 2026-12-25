# UIX-325: The console's "Log out" signs the user back in when a request is still running

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (failed in CI on 2026-12-25; reproduced by the new case in `session.spec.ts`) |
| Mode | Both |
| Component | `web/console/src/services/api/client.ts` (`reauthenticate`), `web/console/src/services/api/auth/index.ts` (`logout`) |
| Standard | UIX-001 (signing out of the console ends the session for good) |
| Found | Playwright run of pull request #217 |

## Summary
"Log out" ends the console session and then sends the browser to the hosted login to end the SSO session. A console request that was still running answered 401 after the first step. The client took that for an expired session and reloaded the page. The reload cancelled the redirect, the SSO session stayed alive, and the console signed the user back in without asking.

## Impact / failure scenario
An admin on a shared computer clicks Log out while the dashboard is still loading. The dashboard comes back, signed in. Someone who has already turned away leaves an open admin session behind.

## Evidence
Trace of the reproduction: `POST /logout` 200, `GET /dashboard/summary` 401, `GET identity/oauth/end_session` cancelled, `GET /dashboard` 200.

## Acceptance criteria
- [x] A 401 that arrives after signing out has started does not navigate.
- [x] The user ends on the signed-out page, also after a reload.

## Fix 2026-12-26
`logout` calls `stopReauthentication()` first, so a late 401 is ignored. Signing out always leaves the page, so nothing has to turn it back on.

**Tests:** `session.spec.ts` "a request that answers 401 during sign-out does not sign the user back in" (failed before the fix), `client.reauth.test.ts`, `logout.test.ts`.
