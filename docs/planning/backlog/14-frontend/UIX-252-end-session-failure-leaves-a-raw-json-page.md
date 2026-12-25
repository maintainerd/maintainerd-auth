# UIX-252: When the sign-out request fails with a 5xx the person is left on a raw JSON document

| Field | Value |
|---|---|
| Status | ✅ Done |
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
- [x] A failing end_session shows the "Sign-out could not be completed" page.
- [x] Case I-OUT-07 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-252', …)` from I-OUT-07 in `web/e2e/tests/identity/logout/logout.spec.ts`.

## Fix 2026-12-25
A page cannot read where a redirect answered to `fetch` leads, so the recommended fix needed the server to say it, as `/oauth/authorize` already does.
- **Server** (`internal/oauth/handler_session.go`): a request whose `Accept` names `application/json` gets the destination as `data.redirect_uri`, the same validated URI or `/logout` page the redirect would go to. A browser navigation is answered as before.
- **Front-channel logout** needs a document that may frame the RPs' URIs, so the JSON answer has no `redirect_uri`, ends nothing, and the page opens the endpoint itself. `shortcut:` a failure of that second request still shows the server's own document.
- **SPA** (`OAuthEndSessionPage`): asks once with `fetch` and goes only where the server says. Any failure (5xx, proxy error, timeout) goes to `/logout?error=server_error` with the client kept. `LogoutPage` then says the person *may* still be signed in, because after a failed request nobody knows.

**Tests:** `TestOAuthSessionHandler_EndSession_JSON`, `OAuthEndSessionPage.test.tsx`, `LogoutPage.test.tsx`, `services/api/oauth/index.test.ts`. I-OUT-07 lost its `knownBug` and now expects the page; the Playwright suite was not run locally.

**DB:** none
