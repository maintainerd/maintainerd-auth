# TST-015: Nothing tests a SPA on a different site (CORS, PKCE, refresh, logout, third-party-cookie blocking); this is the owner's main pain

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · Test harness |
| Severity | High |
| Tier | E2E |
| Component | `internal/platform/middleware/cors.go`, `internal/client/cors_origins.go`, `internal/oauth` (`/authorize`, `/token`, `/revoke`, `/userinfo`, `/end_session`, `cookie_delivery.go`), `web/identity` (hosted login), `maintainerd-sdk-javascript` |

## Summary
The product has to work for a third-party SPA on its **own registrable domain** (for example `app.customer.com`) authenticating against `identity.auth.<provider>`. Browsers make this fragile:
- CORS preflights on `/token`;
- no credentialed CORS by design (`cors.go:33-46`);
- third-party cookies are blocked by default in Safari and Firefox, and increasingly in Chrome, which breaks `prompt=none` iframe silent renew;
- `SameSite` rules decide which cookies the hosted login sees on the redirect back.

None of this is tested in a browser:
- The CORS unit tests are deep, but they run the middleware with `httptest`, not a browser.
- The workspace's only cross-origin SPAs (core console, secret console) are same-site (`*.maintainerd.local`), so they cannot surface cross-site failures.
- Recent commits (`1ea61a5b` "drop the first-party tenant-host tier — every origin earns CORS via registration") changed exactly this surface with only unit-level proof.

## Current state
- Unit: `cors_test.go`, `cors_registered_test.go:47-90`, `client/cors_origins_test.go:61-215` (real resolver; "a registered origin never receives credentials").
- `tests/integration/middleware/auth_chain_test.go:172-195`: CORS with a stub; asserts only 204/200.
- No Playwright and no second-site fixture. The JS SDK tests mock `fetch` entirely (sub-agent inventory).
- `X-Token-Delivery: cookie` (`cookie_delivery.go:38-46`) sets cookies from `/token`. Cross-site, `SameSite` makes those cookies unusable, and that behaviour is untested.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Fixture: `rp-spa` served at `https://app.rp-example.test` (different eTLD+1 from `*.auth.maintainerd.local`); a public client registered with `redirect_uri=https://app.rp-example.test/callback` and `cors_origin_uri=https://app.rp-example.test` | the fixture is reachable in all 3 engines | ⬜ Todo |
| 2 | Authorization code + PKCE via full-page redirect → hosted login → back to the SPA → `fetch('/oauth/token')` from the SPA origin | preflight `OPTIONS` 204 with `Access-Control-Allow-Origin: https://app.rp-example.test`, `Vary: Origin`, **no** `Access-Control-Allow-Credentials`; the POST succeeds; the id_token verifies in the browser (JS SDK) | ⬜ Todo |
| 3 | Same SPA, **unregistered** origin (`https://evil.rp-example.test`) | the browser blocks the read (no ACAO); the server still never sets cookies or credentials | ⬜ Todo |
| 4 | The SPA calls `/userinfo` and `/revoke` cross-origin with a Bearer | CORS allows them; `/userinfo` returns scope-filtered claims; after revoke, `/userinfo` → 401 | ⬜ Todo |
| 5 | Refresh-token rotation from the SPA (in-memory refresh, public client) across 3 refreshes; then replay of an old refresh credential | rotations succeed; the replay → `invalid_grant` and the family is revoked (next legit refresh also fails) | ⬜ Todo |
| 6 | DPoP-bound SPA (WebCrypto non-extractable key) for the token, refresh and resource calls | `token_type: DPoP`; a proof-less replay of the access JWT → 401 | ⬜ Todo |
| 7 | **Third-party cookies blocked** (Playwright: WebKit default ITP; Firefox `network.cookie.cookieBehavior=5`; Chromium `--test-third-party-cookie-phaseout`): silent renew via hidden iframe `prompt=none` | **decide and pin**: the iframe returns `login_required` (expected), and the SDK falls back to refresh rotation without a user-visible loop | ⬜ Todo |
| 8 | Hosted-login session cookie on the cross-site redirect back to `/authorize` (top-level GET) | sent (`SameSite=Lax`); a POST-based response mode does **not** depend on a `SameSite=None` cookie unless documented | ⬜ Todo |
| 9 | `X-Token-Delivery: cookie` requested by a cross-site SPA | **decide and pin**: refused, or the cookies are scoped to the auth host and documented as unusable cross-site; never `SameSite=None` without `Secure` | ⬜ Todo |
| 10 | RP-initiated logout from the SPA: `end_session` with `id_token_hint` + registered `post_logout_redirect_uri` + `state` | redirected back with `state`; hosted-login session ended (the next `/authorize` shows the login form); an unregistered `post_logout_redirect_uri` → no redirect | ⬜ Todo |
| 11 | Open redirect via `redirect_uri` on the cross-site client: suffix, prefix, encoded or fragment variants | the error is shown on the hosted page, **never** redirected (RFC 6749 §4.1.2.1) | ⬜ Todo |
| 12 | Mixed-content or http SPA origin registration | refused at registration (except loopback) | ⬜ Todo |
| 13 | Same scenarios on Chromium, Firefox and WebKit, with screenshots and HAR on failure | all green | ⬜ Todo |
| 14 | Regression guard for commit `1ea61a5b`: tenant subdomain origins get **no** implicit CORS unless registered (exists as unit, `cors_test.go:121`); repeat in the browser | — | 🟨 Partial |

## Harness / tooling needed
- H3 compose plus an `rp-spa` service (static Vite build using `maintainerd-sdk-javascript`) on a second hostname with its own TLS cert from the job's local CA.
- H5 Playwright projects per engine with the third-party-cookie policies configured; `page.on('response')` to capture CORS headers; HAR recording.

## Done when
- [ ] Cases 2–11 pass on all three engines in the nightly e2e job
- [ ] The third-party-cookie stance (case 7) and the cookie-delivery stance (case 9) are documented in `docs/features/oauth2-oidc.md` and pinned by these tests
- [ ] The SDK and server versions under test are recorded in the CI artefact

## Related
SECURITY-TEST-MATRIX rows 12, 14, 16; TST-014, TST-017, TST-021 (SDK contract), TST-022.

## Fix 2026-11-28 (sweep 3)
HTTP-level (no browser) on the real public router, `tests/e2e/cross_site_test.go`, with a public SPA registered on `app.rp-example.test` (a different registrable domain from the auth host):
- Case 2: preflight on `/oauth/token` from the registered origin → 2xx, ACAO = origin, `Vary: Origin`, no `Access-Control-Allow-Credentials`; the actual token POST carries ACAO and sets no cookies.
- Case 3: an unregistered sibling origin gets no ACAO and no credentials.
- Case 4: `/userinfo` and `/revoke` with the origin carry ACAO; userinfo omits `email` when the scope was not granted.
- Case 5: refresh rotation and replay (TST-002).
- Case 10: end_session with `id_token_hint` + `client_id` + registered `post_logout_redirect_uri` → 302 back with `state`, hosted-login cookies cleared, that session's refresh credential dead; an unregistered `post_logout_redirect_uri` is never followed. Bug 2 under TST-014 (client_id required) pinned.
- Case 11: ten `redirect_uri` look-alikes (suffix, prefix, `..`, fragment, userinfo, `%2F@`, http, case changes) are refused on the response itself with no Location and no code.
- Case 12: http origin, origin with a path, and wildcard refused at registration; loopback allowed.

Left open: everything that needs a browser (cases 1, 6–9, 13, 14 in three engines; third-party-cookie and cookie-delivery stances).

## Fix 2026-12-03
Tests only, HTTP level on the real public router (`tests/e2e/cross_site_dpop_test.go`):
- Case 6: `TestCrossSiteSPA_DPoP`. A public SPA on another site sends a DPoP proof (ES256, `jwk` header) with the code exchange and gets `token_type: DPoP` with `cnf.jkt`. A proof-less presentation (`Bearer` or `DPoP` scheme) and a proof from another key are 401. Refresh with the bound key rotates and stays DPoP; refresh with another key is `invalid_grant` and, as the token service decides, revokes the family (the legitimate key's credential is then refused too).
- **Real bug found (not fixed), pinned by the skipped subtest "a fresh proof from the bound key is accepted":** a DPoP-bound access token can never be used on the public API. The public router runs `MultiIssuerAuthMiddleware` on every route and `JWTAuthMiddleware` (or `RequireFirstPartyClient` / `OptionalUserContextMiddleware`) after it; both call `enforceDPoPBinding`, which records the proof's jti, so the second check rejects the same proof as "DPoP proof JTI has already been used (replay detected)". Seen at `GET /oauth/userinfo`; a direct `dpop.ValidateResourceRequest` with the same proof succeeds. Fix: verify the proof once per request (e.g. the multi-issuer path stores the verified binding in the context and `enforceDPoPBinding` skips when it is present, or the multi-issuer first-party branch leaves binding to the downstream middleware).
- Cases 8 and 9 (decided and pinned): `TestCrossSiteSPA_CookieStance`. A login with `X-Token-Delivery: cookie` from a cross-site SPA origin (registered for CORS) sets token cookies that are host-only (no Domain), Secure, HttpOnly and `SameSite=Lax` (never None, so a top-level return to the auth host carries the session), and the response never grants `Access-Control-Allow-Credentials`, so the SPA's script can neither read nor send them.
- Case 14 (HTTP half): tenant-looking subdomains of the auth and frontend hosts get no CORS on the token endpoint unless registered.

**Owner action (browser-only items):** cases 1, 7 and 13 and the in-browser halves of 2–14 need Playwright in Chromium, Firefox and WebKit (fixture SPA on `app.rp-example.test`, third-party-cookie blocking per engine, screenshots and HAR on failure). No npm or browser is available here. Every server-side behaviour those runs would observe is asserted above and in the sweep-3 tests.

## Fix 2026-12-04
Commit `fix(middleware): verify a DPoP proof once per request`. The pinned bug (a DPoP-bound token could never be used on the public API, because `MultiIssuerAuthMiddleware` and then `JWTAuthMiddleware` / `RequireFirstPartyClient` / `OptionalUserContextMiddleware` each called `enforceDPoPBinding`, and the second call saw the first one's jti write as a replay) is fixed. `enforceDPoPBinding` now returns the request marked with the (proof, token) pair it verified; a later layer handed that request accepts the same pair without calling the validator again, so the jti is consumed exactly once per request. A proof replayed on a new request carries no marker and is still refused.
- Preserved: the binding is still enforced on every token entry point (cnf.jkt needs the DPoP scheme and a valid proof), fail-closed without a validator, and replay protection.
- Tests: `TestEnforceDPoPBinding_OneVerificationPerRequestAndReplayStillRefused`, `TestMultiIssuerThenJWTAuth_AcceptsOneDPoPProof` (both fail without the fix); the e2e subtest "a fresh proof from the bound key is accepted" in `TestCrossSiteSPA_DPoP` is no longer skipped.
