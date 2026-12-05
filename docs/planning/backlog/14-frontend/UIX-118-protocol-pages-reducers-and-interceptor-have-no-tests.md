# UIX-118: Protocol pages, auth reducers and the axios interceptor have no tests, and there is no accessibility gate

| Field | Value |
|---|---|
| Status | 🟨 Partial (Playwright protocol smoke not added; AccountLinkPage, ErasurePage, LoginSuccessPage still lack page tests) |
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
