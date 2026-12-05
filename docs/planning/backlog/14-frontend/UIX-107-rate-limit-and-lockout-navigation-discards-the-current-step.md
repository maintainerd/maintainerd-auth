# UIX-107: A 429 or 423 anywhere in sign-in navigates to a full-screen page and discards the step in progress

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX / Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/services/api/client.ts`, `web/identity/src/components/auth/AppBootstrap.tsx`, `web/identity/src/pages/too-many-requests/TooManyRequestsPage.tsx`, `web/identity/src/pages/account-locked/AccountLockedPage.tsx` |
| Standard | Auth0 / Cognito hosted UI (inline throttle and lockout messages); WCAG 2.2.1 |
| Found | Frontend audit 2026-12-03 |

## Summary
The axios interceptor navigates to `/too-many-requests` on every 429 except `/account`, `/profile`, `/me/`, `/recovery/`, and to `/account-locked` on every 423. The backend now throttles per IP, per tenant, per user and per phone on every credential route (`85a1e7d2`, `5fe3fbf0`, `fd7c0066`). Hitting "Resend code" twice during MFA, or the SMS send limit, throws away the MFA challenge, the typed phone number and the OAuth flow. The status pages offer only "Back to Login".

## Evidence
- `services/api/client.ts:114`: `NO_LIMIT_REDIRECT_ENDPOINTS = ['/account', '/profile', '/me/', '/recovery/']`.
- `client.ts:220-242`: `limitRedirectHandler?.('rate_limited', retryAfter)` / `('locked')`.
- `AppBootstrap.tsx:53-68` performs the navigation with `replace: true`.
- `TooManyRequestsPage.tsx`, `AccountLockedPage.tsx` take no flow context and use their own visual style (UIX-111).

## Impact
Users lose their place mid-MFA or mid-SMS and must restart from the relying party; the redirect also hides which action was throttled.

## Recommended fix
1. Remove navigation from the interceptor for request-level throttles; reject with `ApiError{code:'rate_limited', retryAfter}` / `{code:'account_locked'}`.
2. Auth forms render an inline alert with a live `Retry-After` countdown and disable the triggering button until it ends (`role="status"`, `aria-live="polite"`).
3. Keep full-screen pages only for bootstrap-level failures (maintenance, tenant unavailable), reached from `BootGate` (UIX-110), not from axios.
4. Lockout inline copy offers recovery code and password reset, keeping the flow (UIX-106).

## Acceptance criteria
- [ ] A 429 on `/login/mfa/send-sms` keeps the MFA step on screen with a countdown.
- [ ] A 423 on `/login` shows the lockout message inline with recovery options; the OAuth flow survives.
- [ ] No API response causes navigation by itself.

## Tests to add
- Interceptor: 429/423 reject without calling a navigation handler.
- `LoginMFAStep` / `LoginForm`: countdown renders and re-enables.

## Related
AUN-003, UIX-104, UIX-106, UIX-110, UIX-111.

## Fix 2026-12-03
- The interceptor no longer navigates on 429 or 423: it rejects with `code: 'rate_limited'` / `'account_locked'` and `retryAfter`. Only service-level states navigate (maintenance, suspended tenant). Note the backend answers a lockout with 401 + `account_locked` (no 423 exists), now coded (UIX-104).
- New `hooks/useCooldown.ts`. `LoginForm` shows the throttle or lockout inline, disables Sign in with a live "You can try again in N seconds" (`role="status"`, `aria-live="polite"`), and a lockout offers "Reset your password" / "use a backup code" links that keep the flow query. `LoginMFAStep` shows errors inline (no toasts), disables resend/verify during the countdown and keeps the challenge; it is now a `<form>` (Enter submits).
- `/account-locked` and `/too-many-requests` remain routable but nothing sends users there any more (cleanup with UIX-116).
Tests: `services/api/client.test.ts` (429 and 423 reject without calling the handler), `LoginForm.test.tsx` lockout inline + countdown + disabled button + flow-keeping link, `LoginMFAStep.test.tsx` (429 on resend keeps the step with countdown; Enter submits).
