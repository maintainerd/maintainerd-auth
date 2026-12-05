# UIX-005: A suspended or unavailable tenant and OAuth callback errors have no screen: admins bounce through SSO or land on "No access"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Parity |
| Severity | Medium |
| Confidence | Confirmed (traced in code, not run) |
| Mode | Console |
| Component | `web/console/src/services/api/auth/index.ts`, `components/auth/AppBootstrap.tsx`, `components/auth/RouteGuard.tsx`, `pages/auth/OAuthCallbackPage.tsx`, `services/api/oauth/index.ts`, `utils/oauthFlow.ts` |
| Standard | RFC 6749 §4.1.2.1 (authorization error response), Keycloak realm disabled page |
| Found | Frontend audit 2026-12-03 |

## Summary
MTN-003 (`d14d62ac`): a suspended or inactive tenant admits no sign-in, its console included, and an existing session gets 403 `tenant_unavailable`. OAU-013 (`c81be1ae`): authorization errors now come back to the client's `redirect_uri` as `?error=…&error_description=…&state=…`.

The console handles neither:
- `GET /account` 403 is read as "anonymous", so the guard starts silent SSO, then a visible redirect to identity, which refuses the login. No screen says "this tenant is suspended".
- `/auth/callback?error=access_denied&…` is treated as "no code" and navigates to `/no-access` with no message; the pending flow is not cleared. A failed token exchange (RFC 6749 body) is only logged.

## Evidence
- `services/api/auth/index.ts:173-178`: `if (apiErr?.status === 401 || apiErr?.status === 403) return null` (anonymous).
- `components/auth/RouteGuard.tsx:28-30`: anonymous on a protected path → `ConsoleOAuthRedirect`.
- `pages/auth/OAuthCallbackPage.tsx:27-33` (`!code` → failed), `:51-53` (`console.error` only), `:57-61` (→ `/no-access`).
- `services/api/oauth/index.ts:150` raw axios for the token exchange (no `ApiError`).
- `utils/oauthFlow.ts:56-62`: a state mismatch returns `null` without removing the stored flow (also TST-022).

## Impact
A platform operator suspends tenant B; B's admin sees the console flicker to the identity login, which then shows an error that does not mention the console. Consent denied, `login_required`, `interaction_required`, or a misconfigured redirect all show "You don't have access", which sends people to the wrong fix.

## Recommended fix
1. `validateAuthentication`: 401 → anonymous; 403 with `code === 'tenant_unavailable'` → boot state `tenant-unavailable`; other 403 → anonymous (as today). Feed `maintenance_mode` (503) the same way.
2. A `TenantUnavailablePage` (shared layout with the other status pages) that says the tenant is unavailable, does **not** start SSO, and tells root IT where to act. The backend does not disclose suspended vs inactive publicly (TEN-025), so the copy stays generic.
3. `OAuthCallbackPage`: if `error` is present, clear the pending flow, map `access_denied | login_required | interaction_required | consent_required | invalid_request | unauthorized_client | server_error | temporarily_unavailable` to short messages, show `error_description` escaped as secondary text, and offer "Try again" (starts a fresh flow) instead of `/no-access`.
4. Token exchange: parse `{error, error_description}` into `ApiError` (shared client).
5. Clear the stored flow on a state mismatch.

Preserves: the four-state session verdict, flash-free gating, `/no-access` for the real tenant-isolation case.

## Acceptance criteria
- [ ] With the tenant suspended, opening the console shows the tenant-unavailable screen with no redirect to identity.
- [ ] `/auth/callback?error=access_denied&state=<valid>` shows a "sign-in was cancelled" message and a retry button, and the pending flow is gone.
- [ ] A failed token exchange shows its `error_description`.

## Tests to add
- `services/api/auth/index.test.ts`: 403 `tenant_unavailable` → boot state, plain 403 → anonymous.
- `OAuthCallbackPage.test.tsx`: each `error` value renders its message; pending flow cleared; state mismatch clears the flow.

## Related
MTN-003, OAU-013, OAU-015, TEN-025, UIX-004, UIX-011, UIX-104 (identity counterpart), TST-022.

## Fix 2026-12-03
- `services/api/errors.ts`: `onTenantUnavailable`/`reportTenantUnavailable`. The API client reports any `tenant_unavailable` (403) or `maintenance_mode` (503) once; `AppBootstrap` subscribes before the session probe and renders the new `pages/tenant-unavailable/TenantUnavailablePage.tsx` (generic copy, per TEN-025; separate maintenance copy; "Try again" reloads; never starts SSO). Works at boot and mid-session. Those errors raise no toast (`isSilentError`).
- `validateAuthentication`: `tenant_unavailable` propagates instead of reading as anonymous; 401 and plain 403 stay anonymous.
- `OAuthCallbackPage`: `?error=` is mapped (access_denied, login_required, interaction_required, consent_required, invalid_request, unauthorized_client, server_error, temporarily_unavailable), `error_description` shown as text, the pending flow cleared, "Try again" starts a fresh flow; no more `/no-access` for callback errors. `exchangeAuthorizationCode` turns the RFC 6749 body into an `ApiError` carrying `error_description`. `consumePendingOAuthFlow` clears the stored flow on a state mismatch (TST-022).
- Preserved: the four-state verdict, flash-free gating, `/no-access` for the tenant-isolation case.
- Tests: `components/auth/AppBootstrap.test.tsx`, `pages/auth/OAuthCallbackPage.test.tsx` (each error, escaping, flow cleared, retry, state mismatch, failed exchange), `services/api/auth/validateAuthentication.test.ts`, `services/api/errors.test.ts` (report + silent). All fail on the old code.
- Open: a proper boot state machine is UIX-011; the screen's layout will follow UIX-013.
