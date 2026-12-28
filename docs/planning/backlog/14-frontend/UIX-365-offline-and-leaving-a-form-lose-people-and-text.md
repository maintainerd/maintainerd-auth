# UIX-365: Offline looks like an empty system, and the menu drops unsaved text

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/platform/src/hooks`, `web/console`, `web/identity` |

## Summary
Found by using both apps in unusual ways:

1. Without a connection, a list said "No users yet. Add your first user", and a save showed a spinner that never ended. The query library waits in silence for the connection by default.
2. Opening a page whose code was not loaded yet said "A new version is available", also when the person was just offline, and stayed there when the connection came back.
3. Unsaved text in a form was dropped without a question when the person left by the menu, feature search, the Create menu or the browser's back button. Only Cancel and the back link asked.

## Fix
1. `networkMode: "always"`: a request without a connection fails at once with "We could not reach the server. Check your internet connection and try again." The text stays in the form and lists load again when the connection is back.
2. `usePageFailure`: "You are offline"; the page opens by itself once the connection is back.
3. `useLeaveBlocker` in each app's root layout asks the form's own question for every way out. Moves of the app itself, such as going to the list after a save or to the sign-in page when the session ended, are not held.

## Decided, not changed
Two people (or tabs) editing the same record: the last save wins, as in Keycloak and Auth0. The audit log keeps both.

## Proof
`useLeaveBlocker.test.tsx`, `usePageFailure.test.ts`; by hand with `tools/scripts/odd1.mjs` to `odd4.mjs`.

## Follow-up, found by the browser tests on GitHub
- The page that was just saved can stay on screen until the next one's code has loaded. Pressing Back in that moment asked about text that was saved, and got stuck. The blocker now lets go of a page as soon as the app has moved on.
- After an app with a secret was created, "I have stored these credentials" did nothing: the form behind the panel still counted as unsaved.
