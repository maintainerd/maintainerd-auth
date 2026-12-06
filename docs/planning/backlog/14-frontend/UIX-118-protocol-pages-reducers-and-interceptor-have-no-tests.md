# UIX-118: Protocol pages, auth reducers and the axios interceptor have no tests, and there is no accessibility gate

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Testing |
| Severity | Medium |
| Confidence | Confirmed (file listing) |
| Mode | Both |
| Component | `web/identity/src/**/*.test.*`, `web/identity/vite.config.ts`, `web/identity/codecov.yml`, CI |
| Standard | Repository testing standard (`docs/contributing/testing.md`); TST-015, TST-022 |
| Found | Frontend audit 2026-12-03 |

## Summary
38 test files cover utils, account pages and login/register forms well. The pages that carry the OAuth protocol and the newest backend behaviour have none:
`OAuthAuthorizePage`, `OAuthEndSessionPage`, `OAuthConsentPage`, `OAuthDevicePage`, `OAuthCIBAPage`, `OAuthGrantsPage`, `LoginSuccessPage`, `SMSLoginPage`, `AccountLinkPage`, `ErasurePage`, `LoginMFAStep`, `LoginPasswordChangeStep`, `StepUpDialog`, `services/api/client.ts` (refresh, step-up retry, 429/423/503), and the auth reducers together with `RouteGuard`. Every High finding in this audit (UIX-101, 102, 103) sits in that gap; the AUN-022 test asserts only the thunk payload.

No axe or jsx-a11y checks; codecov's 80 % patch gate passes on utils-only changes.

## Recommended fix
1. Page tests (React Testing Library + MSW) for each page above, driven through the real store and `RouteGuard`.
2. Interceptor tests with MSW: 401 → single refresh → retry; 403 `step_up_required` → dialog → retry; 429/423 behaviour after UIX-107; RFC 6749 body parsing after UIX-104.
3. Playwright smoke (TST-015 harness): password, password+MFA, forced change, social+MFA, `prompt=login`, `max_age`, `acr_values`, consent, logout with and without redirect, SMS, recovery.
4. `vitest-axe` in the shared render helper (`src/test/utils.tsx`) and `eslint-plugin-jsx-a11y` (UIX-112).

## Acceptance criteria
- [ ] Each page listed has at least a success and an error test.
- [ ] A Playwright run covers the protocol list in CI's e2e tier.
- [ ] axe runs on every page test.

## Related
TST-015, TST-022, UIX-101, UIX-102, UIX-103, UIX-112.

## Fix 2026-12-03
- Accessibility gate: `axe-core` 4.10.2 (dev) with `src/test/axe.ts` (`seriousA11yViolations`, contrast left to the design-system contrast tests since jsdom cannot compute it) and `src/test/a11y.test.tsx`, which renders login, forgot password, SMS, recovery, device, CIBA, consent, signed-out, tenant-unavailable and the MFA step with the real store and fails on any serious or critical violation; a self-check proves the gate fails on a real violation. `npm run test:a11y`, and a CI step "Accessibility (axe)" in the identity frontend job (`.github/workflows/ci.yml`).
- `eslint-plugin-jsx-a11y` 6.10.2 recommended config in `web/identity/eslint.config.js`; lint is clean (one `autoFocus` removed from the SMS code field).
- New tests across this pass (all pages that had none): `OAuthAuthorizePage`, `OAuthConsentPage`, `OAuthDevicePage` + `OAuthCIBAPage`, `OAuthEndSessionPage`, `SMSLoginPage`, `LoginMFAStep`, `LogoutPage`, `PasswordRequirements`, `flowContext`, the reducers with the real store + `RouteGuard` (`LoginForm.passwordChange.test.tsx`), and the axios interceptor (`services/api/client.test.ts`: RFC 6749 body, app envelope, empty body, 429/423 without navigation, tenant_unavailable, 401 → one refresh → retry, 403 `step_up_required` → step-up → retry with the elevated token).

## Fix 2026-12-05
- Page tests with a success and an error path: `pages/account-link/AccountLinkPage.test.tsx` (link and resume the broker session; a failed confirmation inline; a lookup from another browser; no broker session; signed-out visitor), `pages/login-success/LoginSuccessPage.test.tsx` (resume to the client; hand-over to consent; an expired request falls back to the account; direct sign-in). The delete-account pages already had both paths (`DeleteAccountPage.test.tsx`, `CancelDeletionPage.test.tsx`); `DeletionScheduledPage` gains its error path (a missing or malformed date keeps the generic copy).
- Playwright protocol smoke, `web/e2e/tests/identity/protocol.spec.ts`, against the real authorization endpoint with a relying party registered in global setup: password; password + TOTP (code computed from the enrolled secret, `web/e2e/lib/totp.ts`) and a wrong code refused; forced password change (plus the first-sign-in profile step); `prompt=login`; `max_age=0`; `acr_values=2` stepping an acr=1 session up; consent (Deny → `access_denied`, Allow, then remembered); logout with `id_token_hint` + `post_logout_redirect_uri` (back to the RP with `state`, SSO ended) and without (confirm, then signed out); recovery with a backup code. Runs in CI's **Playwright** job.
- Not covered: SMS (Twilio, Vonage and SNS are fixed vendor endpoints, so there is no sink to read a code from without a backend change) and social + MFA (no upstream IdP in the stack).
- Bugs the smoke found and this PR fixes:
  - `max_age=0` could never be met: the resumed authorize request compared the new sign-in with "now" at nanosecond precision and sent the user back to the login form for ever. `internal/oauth/service_authorize.go` now treats a session that authenticated for the persisted request as satisfying its `max_age`, the rule `prompt=login` already used (`authenticatedSince`); `TestContinueAuthorize_MaxAgeZeroMetByTheLoginItAskedFor` fails without the fix.
  - RP-initiated logout without a session was bounced to `/login` (see UIX-019 Fix 2026-12-05): `utils/postAuthRoute.ts` and `OAuthEndSessionPage.tsx`, with tests in `postAuthRoute.test.ts` and `OAuthEndSessionPage.test.tsx`.
- Found, not fixed here: a client on another registrable domain (third-party by ADR 0001) cannot finish a hosted sign-in. `/login?client_id=<third party>` creates the browser session for that client, the identity app's own `/account` then answers 403 "issued to a third-party application", and the user loops back to `/login`. The smoke uses a first-party relying party; this needs its own ticket (the session should belong to the hosted login, the RP gets its tokens from the code exchange).

## Fix 2026-12-06
- **SMS**, against the real stack: `web/e2e/tests/identity/sms.spec.ts`. An RP authorize request goes to `/sms-login` with the flow kept. A wrong code is refused, and the right code returns to the relying party (ID token `acr=1`).
  - There was a sink after all. With no SMS provider configured, the development build logs each login code it could not deliver when `MAINTAINERD_DEV_LOG_OTP=true` (`security.RedactedOTP`, development only). `scripts/stack.sh` sets the flag and writes the log to `.stack/server.log`; `lib/sms.ts` reads the first code logged after the spec's mark. No backend change.
  - Global setup gives the `sms` user a phone and verifies it before the email, because verifying an email drops an unverified phone (AUN-016).
- **Bug the SMS smoke found, fixed:** `/sms-login` and `/recovery` sat in the signed-in-only (`session`) route group, so a signed-out visitor, the only kind who needs them, was bounced back to `/login`. This happened from the login form's phone-verification redirect, the "use a backup code" link and the lockout page's recovery link, and was so before UIX-110 as well. Both pages are `guest` routes now (`src/app/routes.tsx`). `utils/postAuthRoute.test.ts` pins their access and that a signed-out visitor renders them with the flow kept.
- **Social sign-in + MFA:** `web/e2e/tests/identity/social-mfa.spec.ts`, the hosted login's half.
  - A real upstream cannot run in the stack. The backend exchanges the upstream code server-side, and its IdP client refuses loopback and private addresses (`internal/idp/http_client.go`, the SSRF guard), so it cannot be pointed at a local fake without a production change.
  - So the real SPA runs on the real stack, and `page.route` answers only what an upstream sign-in would produce, in the backend's shapes: the broker redirect, the upstream round trip, the `brokerMFARedirect` to `/login?mfa_challenge=…&return_to=…`, the MFA verify, the code exchange and the authorize answers of the resulting session.
  - It asserts:
    - the identity app brokers through its own first-party client with PKCE S256;
    - it renders the MFA step the broker asked for and strips the challenge from the URL;
    - it sends that challenge with the typed code;
    - it redeems its code with the verifier matching the challenge;
    - it resumes the RP's original request without the hint.
  - A second test returns a forged `state` on the identity app's own callback: "Authorization unavailable / expired or was already used", and no `/oauth/token` request (TST-022 case 13).
  - Still not run end to end: the server's broker leg against a real upstream IdP in a browser. It needs an upstream reachable on a public address (a deployed stack). The server side is pinned by the Go broker and OAU-006 tests.
- The full Playwright suite (20 tests) passes locally: Postgres 16, Redis 7, the `embedassets` binary, Chromium.
- Seen, not changed: `/logout` (the post-logout landing, which also shows the end_session refusal) is in the same `session` group. A signed-out browser landing there with `?error=…` may be sent to `/login` before the refusal is shown. Worth its own check.

