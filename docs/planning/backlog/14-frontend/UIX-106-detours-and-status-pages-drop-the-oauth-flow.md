# UIX-106: Detours and status pages drop the OAuth flow (`request_id`, `return_to`, `client_id`), stranding users on the identity account page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug / UX |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/register/verify-email/VerifyEmailPage.tsx`, `web/identity/src/pages/too-many-requests/TooManyRequestsPage.tsx`, `web/identity/src/pages/account-locked/AccountLockedPage.tsx`, `web/identity/src/pages/forgot-password`, `web/identity/src/pages/reset-password`, `web/identity/src/pages/sms-login/SMSLoginPage.tsx`, `web/identity/src/pages/recovery/BackupCodeRecoveryPage.tsx`, `web/identity/src/pages/oauth/*`, `web/identity/src/pages/login/components/LoginForm.tsx` |
| Standard | Auth0 Universal Login transaction / Keycloak auth-session continuity |
| Found | Frontend audit 2026-12-03 |

## Summary
The flow context lives in the URL (`request_id`, `return_to`, `client_id`), but most links and buttons build bare paths. Any detour off the login form loses it, and after signing in the user lands on the identity account page instead of the app that sent them.

## Evidence
- AUN-007 pending registration: `RegisterForm.tsx:87-90` keeps the search on the way to `/email-verification`, but `VerifyEmailPage.tsx:108` "Sign in" → `navigate('/login')`.
- `LoginForm.tsx:495-497` "Forgot password?" → `/forgot-password` (no search); reset success → `/login` (`ResetPasswordForm.tsx:101,109,134`).
- `TooManyRequestsPage.tsx:38-40`, `AccountLockedPage.tsx:20-26`: "Back to Login" → `/login`.
- `SMSLoginPage.tsx:69,58`, `BackupCodeRecoveryPage.tsx:95,111,128,145`, `MagicLinkPage.tsx:143,158`: bare `/login` or `/`.
- Authorize / callback / consent error buttons: `navigate('/login')` (`OAuthAuthorizePage.tsx:181`, `OAuthCallbackPage.tsx:118`, `OAuthConsentPage.tsx:63`).
- `AccountLinkPage.tsx:69,138,159`: `<a href="/login">` (full reload, no context).
- Tenant-level `client_id` survives only through the sticky sessionStorage copy (`utils/clientContext.ts:41-48`), which is itself a hygiene problem (UIX-114).

## Impact
A user who forgets their password, verifies their email, hits a throttle or uses SMS/recovery during a relying party's sign-in finishes on the identity account page. The app never gets its code; the user has to start again from the app.

## Recommended fix
1. `useAuthFlow()` returns the flow params from the URL; `flowLink(path)` / `<FlowLink to>` append them. Use it for every in-flow link and navigation (and in `LoginLayout` footer links).
2. Status pages read the flow from `location.state` (the interceptor passes it) or the URL and offer "Back to {App}" via `request_id` continuation where possible.
3. Forgot-password: carry `client_id` (already sent to the backend) and `request_id` into the emailed reset link context so the reset success screen can resume.

## Acceptance criteria
- [ ] Starting from `/oauth/authorize?client_id=X…`: forgot password → reset → sign in returns to X.
- [ ] Register (pending) → verify email → sign in returns to X.
- [ ] 429 → "Back" → sign in returns to X.

## Tests to add
- `flowLink` unit tests; one page test per detour asserting the search is preserved.

## Related
AUN-007, UIX-102, UIX-107, UIX-114.

## Fix 2026-12-03
Root cause: in-flow links and buttons built bare paths (`/login`, `/forgot-password`, `<a href="/login">`), so every detour dropped `request_id`/`return_to`/`client_id`; and an emailed reset link could not know the pending request.

Changes:
- SPA `utils/flowContext.ts`: `FLOW_PARAMS` (`client_id`, `request_id`, `return_to`, `login_hint`, `ui_locales`), `flowSearch()` (keeps only those, drops tokens/signatures/account-link handles) and `useFlowLink()` → `flowTo(path)`. Used by: LoginForm "Forgot password?", ForgotPasswordForm back links, ResetPasswordForm sign-in, VerifyEmailPage sign-in, AccountLinkPage (bare `<a href>` → router `Link`), AccountLocked/TooManyRequests "Back to Login" and recovery link, MagicLinkPage, BackupCodeRecoveryPage, authorize/callback error "Back to sign in", LogoutPage "Sign in again". SMS/recovery pages and the LoginForm lockout links already keep the flow (UIX-102/107).
- Backend: `POST /forgot-password` accepts an optional `request_id` (UUID-validated); it is added to the signed reset link (`service_forgot_password.go`, via request context, no signature change). The SPA sends it and `resetPassword` sends it back verbatim (it is covered by the signature). Reset success → `/login?client_id&request_id` → sign-in resumes the relying party's request (same browser: the binding cookie still guards it). OpenAPI documents the field.

Tests: Go `TestSendPasswordResetEmail_CarriesRequestID`, `TestForgotPasswordRequestDTO_RequestIDMustBeUUID`; SPA `utils/flowContext.test.tsx` (flow keys kept, tokens dropped; ForgotPasswordForm sends `request_id` and its back link keeps the flow).
