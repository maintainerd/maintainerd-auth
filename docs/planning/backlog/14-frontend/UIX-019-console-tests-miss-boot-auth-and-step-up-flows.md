# UIX-019: Console tests miss the risky flows (boot, guards, logout, step-up, OAuth errors); no e2e, no coverage gate applied

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Testing |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/test/*`, `services/api/client.reauth.test.ts`, `vite.config.ts`, `codecov.yml`, CI frontend job |
| Standard | Testing Library + MSW for network; Playwright for end-to-end; coverage thresholds |
| Found | Frontend audit 2026-12-03 |

## Summary
150 test files, mostly component tests with `vi.mock` of hooks. Strong on rendering; weak where bugs hurt:
- No tests for `AppBootstrap`/`RouteGuard` state transitions, logout (UIX-001 would have been caught), step-up retry and reuse, the OAuth callback's error paths, CSRF header wiring, the 401 reload guard (the existing test reads the source with `fs.readFileSync` and regexes it, TST-022).
- `test/utils.tsx` provides Query and a MemoryRouter but no Redux store, so store-reading components are tested only through mocks.
- No MSW; no Playwright; no `coverage.thresholds`; Codecov patch 80 % is configured but CI does not upload (TST-022, TST-023).

## Impact
The highest-risk code paths change often (this week: CSRF, cookie bodies, step-up) and have no safety net; regressions surface in production.

## Recommended fix
1. `renderApp({ route, account, tenant, permissions })` helper with a real store and MSW handlers for `/account`, `/tenant`, `/mfa/step-up/*`, `/logout`, `/oauth/token`.
2. Integration tests: boot states (UIX-011), logout (UIX-001), step-up reuse (UIX-002), callback errors (UIX-005), CSRF header, permission gating (UIX-009).
3. Replace the source-regex test with behavioural tests.
4. Playwright e2e against the dev stack for: sign-in, step-up save, logout, suspended tenant (reuses the backend e2e harness from TST-014).
5. `coverage.thresholds` in `vite.config.ts` (start at today's number; ratchet) and upload in CI.

Preserves: the existing 150 test files and co-location.

## Acceptance criteria
- [ ] Each ticket above ships with its integration test.
- [ ] CI fails when coverage drops below the threshold.
- [ ] One Playwright smoke suite runs in CI.

## Tests to add
As listed above.

## Related
TST-014, TST-022, TST-023, UIX-118 (identity tests), UIX-001, UIX-002, UIX-005, UIX-011.

## Fix 2026-12-04
- Tests landed with each fix: CSRF header and `ensureCsrfToken` (`client.csrf.test.ts`), logout (`auth/logout.test.ts`), step-up reuse (`stepUp.test.ts`, `client.stepup.test.ts`, `StepUpDialog.test.tsx`), boot/tenant-unavailable (`AppBootstrap.test.tsx`, `validateAuthentication.test.ts`), OAuth callback errors and state mismatch (`OAuthCallbackPage.test.tsx`), error model (`errors.test.ts`, `DetailLayout.test.tsx`), access gating (`lib/access.test.ts`, `PrivateLayout.test.tsx`), plus the per-feature tests listed under each ticket.
- `test/utils.tsx` `renderWithProviders` now wraps a Redux store (`createTestStore`, options `permissions`, `isRootTenant`, `userId`).
- Left open: browser e2e (sign in → log out → reload), MSW, a coverage gate in `vite.config.ts`, and replacing the source-regex assertions in `client.reauth.test.ts`.

## Fix 2026-12-05
- Browser e2e against the real stack, one Playwright setup shared with the identity app (`web/e2e`, see its README): `tests/console/session.spec.ts` (sign in → log out → reload: still signed out, and `/account` answers 401), `tests/console/step-up.spec.ts` (an acr=1 session on a trusted device saves the session settings: 403 `step_up_required` → "Confirm it's you" with a TOTP computed from the enrolled secret → the retried PUT persists the value), `tests/console/suspended-tenant.spec.ts` (a suspended tenant's console and hosted login refuse to sign in). CI job **Playwright** in `.github/workflows/ci.yml`, part of `ci-gate`.
- The e2e found a logout bug: the console ends the SSO session before RP-initiated logout, and the identity guard then bounced the anonymous `/oauth/end_session` to `/login`, so the user landed on the hosted sign-in page (and signing in there logged them straight out). Fixed in the identity app (UIX-118 Fix below): `utils/postAuthRoute.ts` lets the end-session routes render without a session, and `OAuthEndSessionPage` skips the confirmation when there is no session to end; the server still only follows a registered `post_logout_redirect_uri`.
- MSW 2.15.0 (dev, pinned): `src/test/msw.ts` (`server`, `setupMswServer()`, unhandled requests fail) and `renderApp({ route, account, tenant, permissions })` in `src/test/utils.tsx`, which renders the real boot gate and route table (`AppRoutes`, now exported from `App.tsx`) over an empty store with `/tenant` and `/account` answered by MSW. `components/auth/AppBootstrap.app.test.tsx`: signed-out landing, signed-in shell, forbidden state for a missing permission, suspended tenant.
- `services/api/client.reauth.test.ts`: the source-regex assertions are gone; 12 behavioural MSW tests (no navigation before bootstrap settles, one reload for a burst of 401s, a second 401 on the same page goes to `/login`, `/` matched exactly, the session probe exempt, a parallel 200 never clears the guard). Each was checked against a mutation of `client.ts` that reintroduces the bug.
- `coverage.thresholds` in `vite.config.ts` at the numbers measured today (59.03 / 81.19 / 63.53 / 59.03, rounded down), enforced by the existing `npm run test:cov` CI step.
- CSRF: the double-submit header was also sent to other hosts (an absolute URL passed to the client); now only to this page's host (`client.ts` `isSameHost`, test in `client.csrf.test.ts`).
- Codecov upload of the frontend coverage stays with TST-022 case 12.
