# UIX-019: Console tests miss the risky flows (boot, guards, logout, step-up, OAuth errors); no e2e, no coverage gate applied

| Field | Value |
|---|---|
| Status | 🟨 Partial |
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
