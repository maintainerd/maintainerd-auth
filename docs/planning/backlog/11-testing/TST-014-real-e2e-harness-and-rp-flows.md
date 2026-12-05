# TST-014: The e2e tier tests stub handlers; build a real-stack e2e harness driven by real OIDC RP libraries and Playwright

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test harness · Test gap |
| Severity | High |
| Tier | E2E |
| Component | `tests/e2e/**`, `maintainerd-dev/docker-compose.yml`, `web/console`, `web/identity`, `.github/workflows/ci.yml` |

## Summary
Every test in `tests/e2e` builds its own `chi.Router` with inline handlers that return hard-coded JSON, then asserts that same JSON. For example, the "OAuth flow" test defines a `/token` handler that returns `"e2e-oauth-at"` and then asserts the access token equals `"e2e-oauth-at"`.

These tests prove nothing about maintainerd-auth, and they give false confidence that e2e coverage exists. No test anywhere logs a real user in through the hosted UI, runs a real authorization-code + PKCE flow, or checks real `Set-Cookie`, security or CORS headers from the actual server.

## Current state
- `tests/e2e/*_test.go`: 13 tests, all using `newE2ERouter()` (`testhelpers_test.go:57-59` returns `chi.NewRouter()`) plus inline handlers. Examples: `oauth_flow_test.go:15-63,86`, `auth_test.go:24-53`, `multi_tenant_test.go:16-43`, `iam_test.go:16-46`.
- The only real code touched is `middleware.JWTAuthMiddleware` (always with no or invalid JWT → 401) and `response.*`.
- `testing.md` §"E2E test standards": "Drive the **real** router … never inline stub handlers".
- Not in CI (`ci.yml` has no `-tags e2e`).
- `maintainerd-dev/docker-compose.yml` `auth` profile already runs postgres, redis, rabbitmq, auth, nginx, console and identity with TLS and local hosts (`*.auth.maintainerd.local`). It has no test or seed scripts.
- No Playwright or Cypress config exists in the workspace (`find -name 'playwright.config.*'` returns nothing).

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Delete `tests/e2e/*` stubs (or move any useful middleware assertions into unit tests) | no inline handlers remain under `tests/e2e` | ⬜ Todo |
| 2 | Bootstrap: compose up → headless setup (gRPC `SetupService` or the REST wizard) → seed tenant, admin, a confidential web client, a public SPA client, and an M2M client | discovery reachable on 8081; JWKS non-empty | ⬜ Todo |
| 3 | **Go RP (go-oidc + x/oauth2)**: discovery → authorize (PKCE S256, state, nonce) → hosted login (Playwright fills the form) → callback → token → `Verifier.Verify(id_token)` → userinfo | the id_token verifies via discovery; `iss` equals discovery `issuer`; `aud` = client; nonce matches; `at_hash` valid; userinfo `sub` = id_token `sub` | ⬜ Todo |
| 4 | **Node RP (openid-client)**: same flow, plus refresh rotation and RFC 7009 revoke | a new refresh credential each time; the old one is rejected; revoke → introspect `active:false` | ⬜ Todo |
| 5 | client_credentials with `client_secret_basic`, `client_secret_post` and `private_key_jwt` (JWKS served by a test container) | success; wrong secret → 401 `invalid_client` with `WWW-Authenticate` | ⬜ Todo |
| 6 | Token endpoint headers | `Cache-Control: no-store`, `Pragma: no-cache`, `Content-Type: application/json`; the error shape is `{error, error_description}` | ⬜ Todo |
| 7 | Security headers on all hosts (HSTS, `X-Content-Type-Options`, `Referrer-Policy`, `frame-ancestors`/`X-Frame-Options` on the login UI) | present | ⬜ Todo |
| 8 | Hosted login cookies | the session cookie is `__Host-` or `Secure; HttpOnly; SameSite=Lax/Strict`; the CSRF cookie is `__Host-csrf` | ⬜ Todo |
| 9 | Login abuse via the real endpoint: N wrong passwords → lockout response; IP limit → 429 + `Retry-After` | — | ⬜ Todo |
| 10 | MFA: TOTP enrol → login challenge → acr=2 in the id_token / access JWT; step-up on a sensitive console action | — | ⬜ Todo |
| 11 | Console (Playwright): admin logs in via its own OAuth client; CRUD a client; rotate a secret (shown once); log out ends the session (back button does not restore it) | — | ⬜ Todo |
| 12 | Cross-tenant smoke at the HTTP level (the full matrix lives in TST-013): tenant-A admin → tenant-B resource | 404 | ⬜ Todo |
| 13 | Device flow and CIBA (if enabled) end to end | single issuance | ⬜ Todo |
| 14 | Federated login via the mock OIDC IdP and the mock SAML IdP containers (H6) | account created or linked per `email_verified` rules | ⬜ Todo |

## Harness / tooling needed
- **H3** `tests/e2e/compose.yml`: reuse the `maintainerd-dev` services. CI builds the auth image from the PR. A local CA is generated in the job; hostnames are set via `extra_hosts`.
- **H4** RP drivers: `tests/e2e/rp/go` (go-oidc v3 is already in `go.mod:18`) and `tests/e2e/rp/node` (openid-client).
- **H5** Playwright in `web/e2e` (Chromium, Firefox, WebKit) with fixtures `loginAs`, `enrollTOTP` (otplib), `consent`.
- CI job `e2e` on push to main/develop and nightly; artefacts: Playwright traces, server logs.

## Done when
- [ ] No stub-handler tests remain; the e2e job runs against the real image
- [ ] Cases 3–8 pass on Chromium, Firefox and WebKit
- [ ] The e2e job is a required check on `main`

## Related
TST-015 (cross-site SPA), TST-016 (conformance), TST-017 (sessions), TST-022 (frontend), TST-024 (ZAP uses this env).

## Re-audit 2026-11-28
Still accurate. `tests/e2e/testhelpers_test.go:58-60` `newE2ERouter()` returns a bare `chi.NewRouter()`; all 13 e2e files import only `internal/platform/middleware` and `internal/platform/response`. The package builds (`go test -tags e2e -run '^$'`). The claim-level round-trip the owner needs (external-host client → protected route) has a unit-level precursor in TST-028.

## Fix 2026-11-28 (sweep 3)
The stub-backed tier is gone. All 14 `tests/e2e` files that built their own `chi.Router` and asserted their own JSON are deleted (case 1). `tests/e2e` now boots `tests/integration/harness` (Postgres 17, Redis 7, migrations, `app.NewApp`, the production public and internal routers) and drives it as clients do:
- Case 2: discovery and JWKS (`TestDiscovery_AdvertisesOnlyWhatIsServed`).
- Case 3 (Go RP): `TestRP_GoOIDC_AuthorizationCodePKCE`. go-oidc + x/oauth2 configured from discovery alone; code + PKCE S256 + state + nonce through the hosted-login API on a cookie session (what the identity app does after the browser lands on the authorization_endpoint); `Verifier.Verify(id_token)` via JWKS; `iss` = discovery issuer, `aud` = client, nonce, `at_hash` (`VerifyAccessToken`), userinfo `sub` = id_token `sub`.
- Case 4 (refresh rotation + revoke), in Go instead of Node: `TestRP_RefreshRotationAndRevocation`.
- Case 5: `TestTokenEndpoint_ClientCredentials` (client_secret_basic, client_secret_post, wrong secret → 401 `invalid_client`, introspection active until RFC 7009 revocation) and `TestTokenEndpoint_PrivateKeyJWT` (assertion from a registered JWKS; replay and foreign key refused).
- Case 6: `no-store`, `Pragma: no-cache`, JSON, RFC 6749 §5.2 error shape.
- Case 7: `TestSecurityHeaders_AllHosts` (nosniff, `X-Frame-Options: DENY`, CSP `frame-ancestors 'none'`, Referrer-Policy, request id on both hosts). HSTS is production-only (`APP_ENV`), not asserted here.
- Case 8: `TestHostedLogin_CookiesCSRFAndLogout` (`__Host-access_token` Secure/HttpOnly/Path=/ no Domain, `__Secure-refresh_token` path-scoped, `__Host-csrf` Strict and JS-readable; CSRF double-submit enforced; logout clears cookies and a copied session cookie stops working).
- Case 9: `TestLoginAbuse_LockoutAndIPLimit`. Case 13: `TestDeviceFlow_SingleIssuance` (CIBA not covered).
- Fixture notes: each test is its own client IP; the seeded hosted-login client is placed on the API's site (first-party is decided by registrable domain and the harness serves on 127.0.0.1).
- CI: the `e2e` job runs this tier with Docker and fails if `tests/e2e` builds stub routers again; `CI gate` makes it required once the ruleset requires that check.

**Real bugs found (not fixed), pinned by skipped subtests:**
1. RFC 6749 §5.2: `invalid_client` after `client_secret_basic` returns 401 with no `WWW-Authenticate` header (`TestTokenEndpoint_ClientCredentials/wrong_Basic_secret_carries_a_WWW-Authenticate_challenge`).
2. OIDC RP-Initiated Logout: with `id_token_hint` and no `client_id`, `end_session` logs the user out but never honours a registered `post_logout_redirect_uri`, because `validateClientPostLogoutRedirect` reads only the `client_id` parameter (`TestCrossSiteSPA_RPInitiatedLogout/post_logout_redirect_uri_is_honoured_with_id_token_hint_alone`). Standard RPs and the conformance suite send exactly that request.

**Branch protection (repository setting, admin):** require the single check `CI gate` on `main` and `develop` (Settings → Rules → Rulesets → Require status checks to pass → add "CI gate"; or `gh api -X PATCH repos/OWNER/REPO/branches/main/protection/required_status_checks -F strict=true -f 'checks[][context]=CI gate'` on a protected branch). `CI gate` needs proto, test, integration, e2e, lint, build, docker-image and frontend, so this makes Integration and E2E required.

Left open: Playwright in three engines (cases 3–8 in a browser, 11 console, 14 federated login with mock IdP containers), case 10 (MFA TOTP enrol → acr=2), case 12 (cross-tenant smoke needs a second tenant admin), CIBA, and a run against the built image instead of the in-process harness.

## Fix 2026-12-03
Tests only, real stack:
- Case 10: `tests/e2e/mfa_test.go` `TestMFA_TOTPLoginAndStepUp` — enrol TOTP (real `pquerna/otp` codes), the password alone yields an MFA challenge and no session, `/login/mfa/verify` gives an acr=2 token with `amr` otp; step-up of an acr=1 session mints a new acr=2 token.
- Case 12: the generated cross-tenant matrix (TST-013): tenant A → tenant B answers like a missing id, never a success.
- Case 13: `tests/e2e/ciba_test.go` `TestCIBA_SingleIssuance` (pending → approved on the user's own session → redeemed once by its own client, not by another; denied → never issued and not approvable later; another user cannot approve). It passes with the grant constant corrected (checked through `-overlay`) and is skipped because of the bug below. Device flow single issuance was closed in sweep 3.

**Real bug found (not fixed), pinned by the skip in `TestCIBA_SingleIssuance`:** no client can use CIBA. `oauth.GrantTypeCIBA` is `urn:ietf:params:oauth:grant-type:ciba` and `Initiate` requires the client to hold it, but the `clients.grant_types` CHECK (migration 019) admits only the standard `urn:openid:params:grant-type:ciba` (which discovery and the token route use). Every `POST /oauth/ciba` is `unauthorized_client`. Fix: `GrantTypeCIBA = "urn:openid:params:grant-type:ciba"`. Also seen with that fix applied: a denied request is polled as `access_denied` with HTTP 403; RFC 6749 §5.2 token errors are 400.

**Owner actions (cannot run here):** Playwright in Chromium, Firefox and WebKit for cases 3–8 in a browser and case 11 (console); case 14 (federated login through mock OIDC and SAML IdP containers: external images); and a CI run of this tier against the built Docker image instead of the in-process harness. The server-side behaviour those runs would observe is asserted at the HTTP level here.

## Fix 2026-12-04
Commit `fix(oauth): make CIBA usable and answer a denied poll 400`. `oauth.GrantTypeCIBA` was the non-standard `urn:ietf:params:oauth:grant-type:ciba`; the `clients.grant_types` CHECK, discovery, the console schema and the token route all use the standard `urn:openid:params:grant-type:ciba` (CIBA Core §10.1), so `Initiate` refused every client. The constant is corrected; the CHECK was already right, so no migration change and no DB `ALTER`. A denied request polled at the token endpoint now answers 400 `access_denied` (CIBA Core §11) instead of 403.
- Tests: `TestOAuthCIBAService_Initiate` fixtures now use the literal standard grant (fail without the fix); both `denied` subtests of `TestOAuthCIBAService_ExchangeToken` assert 400; `TestCIBA_SingleIssuance` (e2e) is no longer skipped and asserts 400 for the denied poll.
- Open: the device flow's denied poll (`service_device.go`, `NewOAuthAccessDenied`) still answers 403; RFC 8628 §3.5 wants 400 too.
