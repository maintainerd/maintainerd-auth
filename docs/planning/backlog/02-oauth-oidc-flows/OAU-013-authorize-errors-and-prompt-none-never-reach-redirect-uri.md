# OAU-013: Authorization errors and prompt=none outcomes never reach the client's redirect_uri; silent auth uses a proprietary postMessage

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx` (in-flight file), `internal/oauth/handler_authorize.go`, `internal/platform/apperror/oauth_error.go` |
| Standard | RFC 6749 §4.1.2.1, OIDC Core §3.1.2.6 (prompt=none errors), OIDC Session Mgmt / oidc-client-ts silent renew contract |

## Summary
Once client_id and redirect_uri are validated, RFC 6749 requires authorization errors (`invalid_scope`, `unauthorized_client`, `access_denied`, `consent_required`, `login_required`, `interaction_required`, …) to be returned to the client by redirecting to `redirect_uri?error=…&state=…`. The backend returns them as JSON and the identity SPA renders them on its own error page, so the RP never learns the outcome. For `prompt=none`, a top-level request without a session is sent to the login page (prompt=none must never show UI), and inside an iframe the SPA posts a custom `maintainerd:oauth:silent` message instead of navigating to the redirect URI, which standard silent-renew implementations never receive.

## Evidence
`web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx:48-63` — iframe results are posted, never navigated:
```ts
window.parent.postMessage({
  type: 'maintainerd:oauth:silent',
  state: searchParams.get('state') || '',
  ...message,
}, targetOrigin)
return true
```
`:139-155` — `login_required` always navigates to the login route (even for top-level `prompt=none`); `:158` — every other error ends in `setError(...)` on the IdP page.
Backend: `internal/oauth/handler_authorize.go:94-99,141-145` write OAuth errors as JSON only; `apperror.OAuthError.RedirectURI` (`internal/platform/apperror/oauth_error.go:40-60`) exists but is used only for consent denial (`service_authorize.go` `HandleConsent`).

## Impact / failure scenario
- oidc-client-ts `signinSilent()` (iframe, `prompt=none`): the iframe never navigates to `silent_redirect_uri` → 10 s timeout error instead of `login_required` or a new code.
- Auth.js / openid-client check-session with `prompt=none` top-level: user is shown a login form instead of the RP receiving `error=login_required`.
- RP requests a scope the client is not allowed → user is stranded on "Validation failed"/"invalid_scope" page at the IdP; the RP cannot show its own error or retry.

## Root cause
The SPA owns the browser leg but implements only the success path of the redirect contract; the API offers no "redirect target for this error" to the SPA.

## Recommended fix
- Backend: for errors raised after client + redirect_uri validation, include `redirect_to` (built with `OAuthError.RedirectURI(redirectURI, state)`) in the JSON error so the SPA can navigate; keep pre-validation errors (unknown client, bad redirect_uri) on the IdP page.
- SPA: if `redirect_to` is present → `window.location.assign(redirect_to)`; for `prompt=none` never render UI — navigate to `redirect_uri` with the code or with `error=login_required|consent_required|interaction_required` (top-level and iframe alike). Keep the postMessage only as an opt-in extension for the first-party console.
- With OAU-002 option A this logic moves server-side (302).

## Acceptance criteria
- [ ] `invalid_scope` (valid client + redirect) → browser lands on `redirect_uri?error=invalid_scope&state=…`.
- [ ] `prompt=none` with no session → `redirect_uri?error=login_required&state=…`, no login page shown.
- [ ] oidc-client-ts `signinSilent()` succeeds with a session and fails fast with `login_required` without one.

## Tests to add
- SPA unit test (vitest) for OAuthAuthorizePage: error with `redirect_to` → `location.assign`; prompt=none + login_required → assign to redirect_uri.
- Handler test: `invalid_scope` response contains `redirect_to` with encoded `state`.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [ECO-021](../08-ecosystem-sdk-integration/ECO-021-silent-auth-uses-proprietary-postmessage-protocol.md)
OAU-002 (browser endpoints), OAU-014 (prompt values), OAU-015 (error shapes).

## Re-audit 2026-11-28
In the all-in-one release image the iframe branch can never run: the embedded SPA server sends `Content-Security-Policy: … frame-ancestors 'none'` and `X-Frame-Options: DENY` on every HTML response (`internal/webui/webui.go:111-112`). So `prompt=none` silent auth is impossible there in any form — the fix (navigate to `redirect_uri` with the result) also needs a deliberate framing policy for the authorize route if iframe silent renew is to be supported (e.g. `frame-ancestors` limited to the client's registered origins), or documentation that RPs must use refresh tokens instead.

## Fix 2026-11-28
- Redirect-URI validation in `Authorize` now runs right after the tenant binding. From then on (deferred `rpError`), errors carry `redirect_to = redirect_uri?error=…&state=…` (new `apperror.OAuthError.RedirectTo`), and `writeAuthorizeError` answers the hosted login with `{redirect_uri: redirect_to}`, which the SPA already navigates to. No SPA change was needed.
- `login_required` and `step_up_required` stay with the hosted login (it handles them), except under `prompt=none`: no-session `prompt=none` now returns `login_required` to the client instead of the login page; `prompt=none` + `idp_hint` returns `interaction_required` to the client. `server_error` and pre-validation errors (unknown client, unregistered redirect_uri) are never forwarded.
- The console's silent-auth listener treats a `redirect_uri` without a code as failure, so it keeps working.
- Tests: `TestAuthorize_ErrorsAfterRedirectValidationGoToTheClient`, `TestAuthorizeHandler_PromptNoneWithoutSessionReturnsToTheClient` (both failed against the old service/handler via overlay); `TestOAuthAuthorizeHandler_Authorize_PromptNoneRejectsBrokerInteraction` updated to the new contract.
- Left open: the embedded SPA server sends `frame-ancestors 'none'`, so iframe silent renew cannot work there; needs a framing decision.

## Fix 2026-11-28 (sweep)
- Not changed. Framing the hosted login for iframe silent renew needs a product decision: industry practice (Keycloak, Auth0) is refresh tokens / `prompt=none` by top-level redirect, with `frame-ancestors` limited to the client's registered origins when iframe renew is enabled.

## Fix 2026-11-28 (sweep 4)
- Framing decision (Cognito/Keycloak parity): the identity SPA may be framed by `'self'` and the console hosts (`https://<console>` and `https://*.<console>`, from `APP_FRONTEND_CONSOLE_HOSTNAME`), so the console's existing `prompt=none` hidden-iframe silent renew works in the single-binary image. `X-Frame-Options: DENY` is dropped for the identity SPA only (it has no allow-list; CSP `frame-ancestors` governs). The console SPA keeps `frame-ancestors 'none'` + `DENY`. Third-party apps renew with refresh tokens or a top-level `prompt=none` redirect (as with Cognito, which does not allow framing its hosted UI); per-client framing origins (Keycloak web origins) are not added.
- `webui.Identity` takes the console host (`internal/server/rest.go`).
- Test: `TestIdentityFrameAncestors` (fails on the old code).
