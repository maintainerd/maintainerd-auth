# TST-022: Frontend OAuth pages, the SPA state check and the CSRF wiring are untested; no coverage thresholds

| Field | Value |
|---|---|
| Status | 🟨 Partial (all cases) |
| Type | Test gap · CI gate |
| Severity | Medium |
| Tier | Unit (Vitest) · E2E (Playwright) |
| Component | `web/identity/src/utils/oauthFlow.ts`, `src/pages/oauth/*`, `src/services/api/client.ts`, `src/components/auth/RouteGuard.tsx`; `web/console/src/utils/oauthFlow.ts`, `src/pages/auth/OAuthCallbackPage.tsx`, `src/services/api/oauth-session.ts`, `src/services/api/client.ts` |

## Summary
The hosted login (identity) and the console are themselves OAuth clients, and they sit on the attacker-reachable path:
- **callback state check**: identity `consumePendingOAuthFlow` returns the flow only if `flow.state === state` (`oauthFlow.ts:96`);
- **CSRF double-submit wiring**: identity `client.ts:60-67` echoes `__Host-csrf` into `X-CSRF-Token`;
- **post-login return_to validation**;
- consent, end-session and device pages.

The `return_to` validator has strong negative tests. The state check has **no** mismatch test in either app. The CSRF wiring has **zero** tests. Every `pages/oauth/*` page is untested.

The two apps also behave differently on a state mismatch, untested in both:
- identity clears the stored flow;
- console keeps it (`console/src/utils/oauthFlow.ts:60-62`: `if (flow.state !== state) return null` happens *before* `removeItem`).

## Current state
- Vitest 3.2.6 in both apps (`package.json` `test`, `test:cov`). There are **no `coverage.thresholds`** in `vite.config.ts`. CI runs `npm run test:cov` but uploads nothing to Codecov (`ci.yml` frontend job). `web/*/codecov.yml` (patch 80 %) is therefore never applied.
- identity: 37 test files / 223 cases. console: 150 / 1063. No MSW (everything uses `vi.mock`).
- Strong: `identity/src/utils/oauthRedirect.test.ts` rejects `//evil`, `https:/\evil`, `javascript:`, credentials-in-authority, and validates the tampered sessionStorage value.
- Weak:
  - `identity/src/utils/oauthFlow.test.ts` has 2 tests, and `crypto.subtle.digest` is stubbed to zeros, so S256 is never verified.
  - `console/src/services/api/client.reauth.test.ts`: 4 of 6 tests `fs.readFileSync` the source and regex it.
- Untested: identity `pages/oauth/{authorize,callback,consent,end-session,grants,device,ciba}`, `LogoutPage`, `AccountLinkPage`, `RouteGuard`; console `OAuthCallbackPage.tsx`, `oauth-session.ts`.
- Core's console has the stricter tests (an RFC 7636 vector and "rejects a mismatched state", `maintainerd/web/console/src/auth/oauthFlow.test.ts:102`). Use it as the model.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | identity and console `consumePendingOAuthFlow` with a wrong `state` | returns null; **storage cleared** (fix the console to match, or pin and document why it keeps the flow) | ⬜ Todo |
| 2 | Missing pending flow, malformed JSON, or a flow older than N minutes | null; storage cleared; the callback page shows an error and never calls `/token` | ⬜ Todo |
| 3 | PKCE: real WebCrypto (jsdom + `@peculiar/webcrypto` or Node `crypto.webcrypto`) with the RFC 7636 Appendix B vector | `challenge == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"` | ⬜ Todo |
| 4 | Callback page with `error=access_denied` / `error=login_required` | no `/token` call; correct UI; `return_to` honoured only if valid | ⬜ Todo |
| 5 | Callback page replay: the same `code` + `state` URL loaded twice (back button) | the second load does not POST `/token` | ⬜ Todo |
| 6 | CSRF wiring (MSW): an unsafe method with a `__Host-csrf` cookie | `X-CSRF-Token` equals the cookie value; a safe method sends no header; a missing cookie sends no header (and the server 403 is surfaced) | ⬜ Todo |
| 7 | CSRF wiring with a cross-origin `baseURL` | the token header is not leaked to another origin | ⬜ Todo |
| 8 | Consent page: the scopes rendered are exactly those from the consent challenge; Deny sends a deny; double-submit of Approve sends one request | — | ⬜ Todo |
| 9 | End-session page: `post_logout_redirect_uri` is used only from the server response, never from the query string | — | ⬜ Todo |
| 10 | Tokens are never written to `localStorage` (console `oauth-session.ts` stores a **marker**: assert no secret material) | — | ⬜ Todo |
| 11 | Replace the source-regex tests in `client.reauth.test.ts` with behavioural MSW tests (401 → reauth once → retry; a second 401 → logout; no infinite loop) | — | ⬜ Todo |
| 12 | Coverage thresholds in both `vite.config.ts`: lines 70 / branches 60 globally, 90 on `src/utils/oauth*` and `src/services/api/client.ts`; upload to Codecov with flags `console` / `identity` | CI fails below the thresholds | ⬜ Todo |
| 13 | Playwright (TST-014): full hosted-login happy path plus a state-tamper test (edit `state` in the callback URL) → error page, no session | — | ⬜ Todo |

## Harness / tooling needed
- `msw` v2 for the axios clients; a real WebCrypto in the Vitest environment; Playwright (H5).

## Done when
- [ ] Cases 1, 3, 6 and 12 are merged (the minimal security set)
- [ ] Every `pages/oauth/*` page has at least one negative test
- [ ] Frontend coverage is gated and uploaded

## Related
SECURITY-TEST-MATRIX rows 13, 15; TST-014, TST-015.

## Fix 2026-11-28 (sweep 3)
Not started: frontend tests need `npm` (vitest, msw, WebCrypto), which this environment forbids, and unverified frontend tests would risk breaking the `frontend` CI job.

## Fix 2026-12-03
Not advanced: every case is in `maintainerd-auth-console` / `maintainerd-auth-identity` and needs `npm` (vitest, msw, WebCrypto) and, for case 13, Playwright — none available here. The server-side contracts those tests rely on are pinned in this repo: CSRF double-submit (`TestHostedLogin_CookiesCSRFAndLogout`), cookie attributes and the cross-site stance (`TestCrossSiteSPA_CookieStance`), redirect handling (`TestCrossSiteSPA_RedirectURIVariantsNeverRedirect`).
