# UIX-114: URL, storage and in-page credential hygiene

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/login/components/LoginForm.tsx`, `web/identity/src/utils/clientContext.ts`, `web/identity/src/hooks/useAuth.ts`, `web/identity/src/components/stepup/StepUpDialog.tsx`, `web/identity/src/services/api/client.ts`, `internal/mfa/handler_mfa.go` |
| Standard | OAuth 2.0 Security BCP §4.2 (credentials in URLs), OWASP ASVS V3.5, V8.2 |
| Found | Frontend audit 2026-12-03 |

## Summary
1. **MFA challenge in the URL**: after social/SAML sign-in the challenge arrives as `/login?mfa_challenge=…` (OAU-006). The SPA reads it (`LoginForm.tsx:52-57,71`) but never removes it, so it stays in the address bar, history and any later Referer until it expires.
2. **Sticky `client_id`**: `clientContext.ts:41-48` stores the last `client_id` in sessionStorage and uses it for later public calls; logout does not clear it (`useAuth.ts:157-167`). A later direct sign-in in the same tab runs under another app's client (its policy, its session client).
3. **PII left behind**: `register_fullname` is written (`RegisterForm.tsx:82`) and never cleared.
4. **Elevated access token in page script**: step-up verify returns an acr=2 access token in JSON (`handler_mfa.go:618`); the SPA attaches it as a Bearer header (`client.ts:210-213`). Everything else in this app is cookie-only (AUN-008).

## Recommended fix
1. After reading `mfa_challenge`, `navigate({search: without('mfa_challenge','mfa_methods','mfa_totp_digits')}, {replace:true})`; longer term the backend hands the challenge through a short-lived httpOnly cookie or a server-side handle.
2. Keep `client_id` only in the URL flow context (UIX-106); delete the sessionStorage copy, or clear it on logout and on any navigation without a flow.
3. Clear all `register_*` keys on logout and after use.
4. Step-up with `X-Token-Delivery: cookie`: the server raises the session's `acr`/`auth_time` (or sets a short-lived step-up cookie) and the interceptor simply retries.

## Acceptance criteria
- [ ] After the MFA step the URL contains no challenge.
- [ ] After logout sessionStorage holds no `client_id` or registration data.
- [ ] No response read by page script contains an access, refresh or ID value.

## Tests to add
- `LoginForm` strips the params; `useAuth.logout` clears storage; interceptor retry without Authorization header.

## Related
OAU-006, AUN-008, UIX-102, UIX-106.

## Fix 2026-12-03
- `LoginForm` reads the federated `mfa_challenge` (with `mfa_methods`, `mfa_totp_digits`) into state and immediately replaces the URL without them, so the bearer handle leaves the address bar, history and Referer.
- Logout clears the remembered `client_id` (`forgetRememberedClientId()` in `utils/clientContext.ts`) and `register_fullname` alongside the existing continuation markers, so nothing steers the next person's sign-in on the same browser.
- URL free text (`error_description`, CIBA `binding_message`) is no longer rendered (UIX-108).
Left open: step-up still hands an acr=2 access token to page script for one retry. The session row is now raised by a step-up (UIX-103), so a cookie-only retry is possible; changing the axios retry is left for a follow-up to keep this pass's step-up behaviour unchanged for the account pages.
Tests: `LoginForm.test.tsx` "strips the MFA challenge from the URL and keeps the step".
