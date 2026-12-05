# UIX-108: Device and CIBA approval show no server-verified request details, and the CIBA binding message is read from the URL

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/device/OAuthDevicePage.tsx`, `web/identity/src/pages/oauth/ciba/OAuthCIBAPage.tsx`, `web/identity/src/pages/login/components/LoginForm.tsx`, `web/identity/src/pages/oauth/callback/OAuthCallbackPage.tsx`, `internal/oauth` (device and CIBA handlers) |
| Standard | RFC 8628 §5.4 (remote phishing), OpenID CIBA Core §7.1 (`binding_message` shown on both devices) |
| Found | Frontend audit 2026-12-03 |

## Summary
- **Device flow**: the page shows only a code box and Approve / Deny. It never shows which application, which scopes or which tenant the code belongs to. A phisher can send a user a device code for their own client ("enter ABCD-EFGH to claim your prize") and the user approves blind. RFC 8628 §5.4 asks the server to show the client and scopes.
- **CIBA**: `binding_message` is taken from the query string (`OAuthCIBAPage.tsx:16`), so anyone who crafts the link chooses what the user reads. The binding message exists to let the user match the two screens; it must come from the server's record of `auth_req_id`.
- **Login and callback**: `error_description` from the URL is rendered inside the branded card (`LoginForm.tsx:392-399`, `OAuthCallbackPage.tsx:184-188`), a content-spoofing vector on the tenant's own domain.

## Evidence
- `OAuthDevicePage.tsx:22-40`: `approveOAuthDevice(code)` / `denyOAuthDevice(code)` with no lookup.
- `OAuthCIBAPage.tsx:15-16`: `const bindingMessage = searchParams.get('binding_message') || ''`.
- Backend has no read endpoint for a pending device or CIBA request (grep `internal/oauth/routes.go`).

## Impact
Device-code and CIBA phishing; trust text on the tenant's login domain controlled by a URL.

## Recommended fix
1. Backend: `GET /oauth/device/lookup?user_code=` and `GET /oauth/ciba/{auth_req_id}` (session-bound, rate-limited) returning client name, logo, tenant, requested scopes (with descriptions), binding message, expiry.
2. SPA: two-step device page (enter code → review client + scopes → approve); CIBA page renders the server binding message and ignores the URL one.
3. Login/callback: render `error_description` only for known broker codes via the error table (UIX-104); otherwise a generic sentence.

## Acceptance criteria
- [ ] The device page shows the requesting client and scopes before Approve is enabled.
- [ ] Changing `binding_message` in the CIBA URL has no effect on the screen.
- [ ] Arbitrary `error_description` text in `/login` is not displayed.

## Tests to add
- Backend handler tests for the two lookups (wrong user, expired, other tenant).
- SPA page tests for both flows.

## Related
OAU-009, `ad88dc65`, UIX-104, UIX-109.

## Fix 2026-12-03
Root cause: no read endpoint existed for a pending device or CIBA request, so the pages approved blind, the CIBA binding message came from the URL, and `error_description` from the URL was rendered inside the branded card.

Changes:
- Backend: `GET /oauth/device/lookup?user_code=` (`OAuthDeviceService.DescribeUserCode`, tenant-scoped through `authorizeDeviceActor`, same "invalid or expired" answer for other tenants) and `GET /oauth/ciba/lookup?auth_req_id=` (`OAuthCIBAService.DescribeRequest`, bound through `authorizeCIBAActor` to the user the request names). Both sit in the hosted-login interaction group (JWT + user context + `RequireHostedLoginSession`, rate limited), return `OAuthPendingRequestDTO{client_name, client_id, scopes, binding_message, expires_at}`. OpenAPI documents both; route golden regenerated (two added lines, same chain as approve).
- SPA: new `components/oauth/RequestedAccess.tsx` (one scope-description table, standard scopes in words, API scopes by name) shared with consent. Device page is two steps: enter code (a `<form>`) → server lookup → "Authorize {client}" with the permissions and a "matches the code on your device" warning → Approve/Deny; a `verification_uri_complete` code is looked up, never auto-approved. CIBA page loads the server record, shows its binding message ("Check that your other screen shows: …") and ignores the URL one; Approve is disabled until the record loads. Errors inline, not toasts.
- `LoginForm` and `OAuthCallbackPage` render the copy for the error code only; the URL's `error_description` is no longer displayed.

Tests: Go `TestDescribeUserCode` (client + scopes; another tenant refused), `TestDescribeCIBARequest` (server binding message; other user refused), `TestCIBAHandler_DescribeRequest` (URL binding_message ignored); SPA `pages/oauth/device/OAuthDevicePage.test.tsx` (no Approve before lookup; client + described scopes; unknown code inline; CIBA server message, URL message ignored), `LoginForm.test.tsx` (URL error_description not rendered).
