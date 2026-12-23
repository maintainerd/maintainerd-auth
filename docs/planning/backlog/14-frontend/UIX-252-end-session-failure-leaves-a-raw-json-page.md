# UIX-252: When the sign-out request fails with a 5xx the person is left on a raw JSON document

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/end-session/OAuthEndSessionPage.tsx` (`window.location.assign` to `/api/v1/oauth/end_session`) |
| Standard | A server error is shown to the user (docs/qa/README.md case G) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
Sign out is a top-level navigation to the API. The handler turns refusals into a redirect to `/logout?error=…`, but any other failure (a 500, a proxy error) is the document the browser renders: `{"success":false,"error":"Internal server error"}`.

## Evidence
- Case I-OUT-07: `end_session` answered 500 (stubbed) → the body of the page is the JSON.

## Impact / failure scenario
The person cannot tell whether they are signed out and has no way back except the browser button.

## Recommended fix
Start the sign-out with `fetch` (credentials included) and navigate only on a redirect answer, showing the refused page for any failure; or have the API render a branded error page for non-redirect failures.

## Acceptance criteria
- [ ] A failing end_session shows the "Sign-out could not be completed" page.
- [ ] Case I-OUT-07 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-252', …)` from I-OUT-07 in `web/e2e/tests/identity/logout/logout.spec.ts`.
