# TST-016: No OpenID Foundation conformance testing (OIDC OP Basic, Config, Dynamic, logout profiles; FAPI 2.0 later)

| Field | Value |
|---|---|
| Status | 🟨 Partial (the OpenID Connect and logout plans run nightly without unexpected failures; FAPI-1 and FAPI-2 fixed and confirmed by the nightly of 2026-12-25; RS256 refusal and FAPI-3 to FAPI-5 need a FAPI client profile) |
| Type | Test harness · CI gate |
| Severity | High |
| Tier | E2E (Conformance) |
| Component | `internal/oauth` (discovery, authorize, token, userinfo, register, end_session, PAR, DPoP), `internal/platform/jwt` |

## Summary
maintainerd-auth positions itself as a Keycloak, Auth0 or Cognito-class OP. Those products prove spec compliance with the OpenID Foundation conformance suite. Here, compliance rests on hand-written unit tests plus a manual checklist item:
- `docs/operations/release-preflight.md:36` "J6 OIDC conformance";
- `docs/features/oauth2-oidc.md:182` cites a `conformance.md` that does not exist.

Recent commits are RFC-conformance fixes found by hand (`17aecdbc` "four RFC-conformance corrections at the authorize/token surface"; earlier, the `iss` comment at `jwt/issuer.go:9-21` documents that **every spec-compliant RP rejected every token** until it was fixed). The suite exists to catch exactly this class of bug automatically.

## Current state
- `find` for `*conformance*` in the workspace (excluding node_modules) returns nothing.
- Discovery, DCR (`handler_register.go`), PAR, DPoP, end_session, `prompt`, `max_age` and `claims` handling exist in code and are unit-tested only.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Plan `oidcc-basic-certification-test-plan` (`client_secret_basic`, static client) against the H3 stack | all modules PASSED; no FAILED; WARNINGs triaged and allow-listed in-repo | ✅ Done |
| 2 | Plan `oidcc-config-certification-test-plan` (discovery + JWKS) | PASSED | ✅ Done |
| 3 | Plan `oidcc-dynamic-certification-test-plan` (DCR; enabled because `handler_register.go` exists) | PASSED, or DCR is explicitly out of scope and disabled in discovery | ✅ Done (N/A: discovery advertises no registration_endpoint) |
| 4 | Plan `oidcc-implicit` / `hybrid` | **N/A**: assert discovery `response_types_supported` excludes them (no accidental support) | ✅ Done |
| 5 | Plan `oidcc-rp-initiated-logout-certification-test-plan` | PASSED | ✅ Done |
| 6 | Plan `oidcc-backchannel-rp-initiated-logout` | PASSED (the notifier is wired since OAU-021: `app/adapters_refresh_revoker.go`) | 🟨 Wired; awaits its first nightly run |
| 7 | Variants: `client_secret_post`, `private_key_jwt`; `response_mode=query` and `form_post` (if advertised) | PASSED | ✅ Done (form_post not advertised) |
| 8 | `fapi2-security-profile-final` (PAR + DPoP or mTLS + PKCE) | PASSED or a gap list | ✅ Done (gap list FAPI-1 to FAPI-5 below; Message Signing N/A) |
| 9 | Conformance results are exported as JUnit and attached to the release; regressions open an issue | — | ✅ Done |

## Harness / tooling needed
- **H8**: `tests/conformance/` with a docker-compose override running `openid/conformance-suite` (server + mongo) next to the H3 stack. Commit plan JSON configs, client registrations and a runner script using the suite's REST API (`run-test-plan.py`) in CI.
- Hostnames: the suite must reach the OP over TLS with a trusted CA (inject the job CA into the suite container).

## Done when
- [ ] Cases 1, 2, 5 and 7 pass in the nightly job; failures block release
- [x] The allow-listed warnings file exists with a justification per warning
- [x] `docs/features/oauth2-oidc.md` links to the latest results instead of a missing file

## Related
TST-014 (stack), TST-017 (logout), TESTING-STRATEGY §1.

## Fix 2026-11-28 (sweep 3)
- Case 4 (and part of 2): `tests/e2e/discovery_test.go` asserts both metadata documents name the token issuer, advertise `response_types_supported = ["code"]` only (no implicit/hybrid), S256-only PKCE, no `registration_endpoint` on the public host, and a non-empty JWKS with no private members.
- Two conformance failures found ahead of the suite (see TST-014 bugs 1–2): missing `WWW-Authenticate` on `invalid_client`, and RP-initiated logout ignoring `post_logout_redirect_uri` without `client_id`. Both would fail `oidcc-basic` / `oidcc-rp-initiated-logout` modules.

Left open: cases 1–3, 5–9 (the OpenID conformance-suite harness itself: compose override, plan configs, runner, JUnit export).

## Fix 2026-12-03
Not advanced. The two conformance failures found earlier (TST-014 bugs 1–2) are fixed on main; a new one is the CIBA grant (TST-014). The harness needs the OpenID conformance suite (its own server, MongoDB and images from the OpenID Foundation registry), an external service not available here. Plan: a compose override running the suite beside the stack, plan configs for `oidcc-basic-certification-test-plan`, `oidcc-config` and `oidcc-rp-initiated-logout`, a runner script that exports JUnit, and a nightly job (TST-023 case 10).

## Fix 2026-12-05 (harness)
The harness is `tests/conformance/` (`make conformance`, nightly job **OpenID conformance**; see `docs/operations/conformance.md`):
- `docker-compose.yml`: Postgres 17 (TLS), Redis, the release image built from `Dockerfile` (backend plus the hosted login) with `APP_ENV=production`, the suite (`registry.gitlab.com/openid/conformance-suite:release-v5.3.5`) with MongoDB, an nginx TLS edge, and a Playwright runner. `gen-secrets.sh` makes a per-run job CA, which the suite's JVM imports, and one leaf for `op.`, `login.` and `suite.conformance.test`.
- `conformance.py` seeds through the real API. It runs setup with `X-Setup-Token`, enrols TOTP for the admin and steps up (management writes need acr=2), and creates the end user (verified email, profile) and four static clients: two `client_secret_basic`, two `private_key_jwt` with a generated RSA key. PKCE is relaxed for this tenant's confidential clients, because the certification profiles send none. It then runs the plans in `plans.json` over the suite REST API, writes `results/junit.xml`, `summary.json` and the HTML export of each plan, and fails on a FAILED, interrupted or timed-out module or a WARNING not in `warnings-allowlist.json` (5 entries, each justified).
- The suite's scripted browser (HtmlUnit) cannot run the hosted login, which is loaded as `<script type="module">`. So the runner plays the user in Chromium on every URL the suite publishes, and uploads the screenshot a module asks for.

Plans: `oidcc-config-certification-test-plan`, `oidcc-basic-certification-test-plan` (static client; it includes `oidcc-server-client-secret-post`), `oidcc-rp-initiated-logout-certification-test-plan`, and `oidcc-test-plan` (`oidcc-server`, `oidcc-refresh-token`, `oidcc-codereuse`) for `client_secret_post` and `private_key_jwt`. Dynamic registration is out (no `registration_endpoint` advertised), and so are back-channel logout (case 6: `NewBackchannelLogoutNotifier` still has no production caller) and FAPI 2.0 (case 8).

Result (local run, Docker): 53 modules, 28 PASSED, 13 REVIEW (the screenshot each one shows is listed in `conformance.md`), 1 SKIPPED (request object refused, as the module allows), 11 WARNING (all allow-listed), 0 FAILED.

OP bugs the suite found, each fixed with a regression test:
1. UserInfo answered 415 to POST: the JSON content-type gate did not exempt `/oauth/userinfo` (OIDC Core 5.3.1). Fixed in `middleware/content_type.go`; test `TestEnforceJSONContentType_OAuthFormEncodedPathsExempt`.
2. The authorization endpoint (hosted login) did not accept POST (OIDC Core 3.1.2.1). The end-session form-POST bridge now also covers `/oauth/authorize` and `/authorize` (`webui.formPostBridge`); test `TestIdentitySPA_AuthorizePostBecomesGet`.
3. `prompt=none` without a session showed the sign-in form instead of returning `login_required`, and an invalid request (unregistered `redirect_uri`) showed a sign-in form instead of the error. The identity app's route guard now lets `/oauth/authorize` reach the server first (`postAuthRoute.ts`); test "lets every authorize request reach the backend before login". The unused `isBrokerAuthorizeRoute` is removed.
4. A `request` object was answered with `invalid_request` on the OP's own page. Now `request_not_supported` goes to the client's `redirect_uri` once the client and `redirect_uri` check out (OIDC Core 3.1.2.6); test `TestOAuthAuthorizeHandler_RequestObjectReturnsRequestNotSupportedToClient`.
5. An invalid or tampered `id_token_hint` signed the browser out without asking: the hosted login skips the confirmation when a hint is present, and end_session ignored the bad hint but cleared the cookies (RP-Initiated Logout 1.0 §2). It is now refused; tests `TestOAuthSessionService_EndSession_Additional/invalid_id_token_hint_is_refused` and `TestOAuthSessionService_EndSession_HintMustBeIDToken`.

Left: case 6 (blocked), case 8 (later), case 9's automatic issue on a regression, a human review of the REVIEW screenshots for certification, and the first run of the nightly job in GitHub Actions. Locally, the suite image was built from the v5.3.5 source because the registry's CDN is not reachable from the sandbox.

## Fix 2026-12-06
Cases 6, 8 and 9 in the harness (`tests/conformance/`, `.github/workflows/nightly.yml`, `docs/operations/conformance.md`). No Go code changed.

**Case 6 (back-channel logout).** The blocker is gone: `NewBackchannelLogoutNotifier` has a production caller (`internal/app/services.go`, wrapped around the refresh-token repository by `app/adapters_refresh_revoker.go`, OAU-021), so every session end, RP-initiated logout included, POSTs logout tokens, and discovery advertises `backchannel_logout_supported`. Wired:
- plan `oidcc-backchannel-rp-initiated-logout-certification-test-plan` (label `oidcc-backchannel-logout`, `plans/oidcc-backchannel.json`);
- a fifth static client `bcl` (`client_secret_basic`, `backchannel_logout_uri` = the suite's `…/test/a/maintainerd/backchannel_logout`, `backchannel_logout_session_required`). Only this client has a URI, so the other logout plan gets no logout tokens it does not expect;
- the auth container trusts the job CA (`SSL_CERT_FILE=/job-ca.crt`) and may dial `suite.conformance.test`, a private address the outbound guard refuses otherwise (`OUTBOUND_ALLOWED_HOSTS`).

**Case 8 (FAPI 2.0).** Plan `fapi2-security-profile-final-test-plan` (label `fapi2-security-profile`, `plans/fapi2-security-profile.json`) with `client_auth_type=private_key_jwt`, `sender_constrain=dpop`, `openid=openid_connect`, `fapi_profile=plain_fapi`: 53 modules for this variant. Two FAPI clients (`private_key_jwt` with a PS256 key, PKCE and `dpop_required`, PS256 ID tokens); DPoP proofs are ES256; the resource is UserInfo. nginx limits TLS 1.2 to `ECDHE-RSA-AES128-GCM-SHA256` and `ECDHE-RSA-AES256-GCM-SHA384` (FAPI 2.0 SP 5.2.1). Not wired:
- `fapi2-message-signing-final-test-plan`: it requires signed request objects (JAR, RFC 9101) at PAR; the OP implements no request objects (`request_parameter_supported=false`).
- mTLS variants: discovery advertises neither `tls_client_auth` nor `tls_client_certificate_bound_access_tokens`.

Gap list. Each listed module is marked expected-to-fail in `tests/conformance/expected-failures.json` with a link here; a FAILED result there does not fail the run, any other outcome still does, and a module that starts passing is printed for removal.

| Gap | Module(s) | Expected | Actual | Spec |
|---|---|---|---|---|
| FAPI-1 | all 52 modules but `…-ensure-unsigned-authorization-request-without-using-par-fails` (every flow authenticates the client at PAR first; `…-discovery-end-point-verification` checks the metadata; `…-ensure-signed-client-assertion-with-RS256-fails` expects RS256 refused) | `private_key_jwt` assertions signed PS256 (or ES256/EdDSA) are accepted at PAR and token; RS256 is refused; `token_endpoint_auth_signing_alg_values_supported` lists PS256/ES256 | Only RS256/RS384/RS512 (and HS* for `client_secret_jwt`) are accepted: `assertionRSAAlgs` in `internal/oauth/authentication.go`. **Verified locally**: the same key at `/api/v1/oauth/par` gives 200 for an RS256 assertion and 401 `invalid_client` "client assertion is invalid" for a PS256 one (the PS256 signature checks out with Go's `rsa.VerifyPSS`); discovery lists `RS256, RS384, RS512, HS256, HS384, HS512` | FAPI 2.0 SP Final 5.4-1 (PS256, ES256 or EdDSA only); suite conditions `FAPI2CheckDiscEndpointTokenEndpointAuthSigningAlgValuesSupported`, `FAPI2CheckKeyAlgInClientJWKs` |
| FAPI-2 | every module that receives an authorization response (masked by FAPI-1 today) | The authorization response carries `iss`; discovery has `authorization_response_iss_parameter_supported: true` | `buildAuthCodeRedirect` (`internal/oauth/service_authorize.go`) adds only `code` and `state`; discovery has no such member (verified locally) | RFC 9207 §2; FAPI 2.0 SP Final 5.3.2.2-7 (suite: `RequireIssInAuthorizationResponse`, FAILURE) |
| FAPI-3 | `fapi2-security-profile-final-ensure-unsigned-authorization-request-without-using-par-fails` | A plain authorization request (no PAR `request_uri`) gets an error page or `invalid_request` | It is accepted and a code is issued; no client or tenant setting requires PAR (nothing like `require_pushed_authorization_requests`). From the code; not run | FAPI 2.0 SP Final 5.3.2.2 (PAR only); RFC 9126 §5 `require_pushed_authorization_requests` |
| FAPI-4 | `fapi2-security-profile-final-ensure-token-endpoint-fails-with-expired-auth-code` | A code redeemed after 62 s gets `invalid_grant` | `authorizationCodeTTL = 10 * time.Minute` (`internal/oauth/service_authorize.go`). From the code; not run | FAPI 2.0 SP Final 5.3.2.1-11 (codes live at most 60 s) |
| FAPI-5 | `fapi2-security-profile-final-ensure-invalid-client-assertions-fail` | An assertion whose `aud` is the token or PAR endpoint, or an array of the issuer and another value, is refused | `authorizationServerAssertionAudiences` (`internal/oauth/authentication.go`) also accepts the token and PAR endpoint URLs, and any `aud` array with one accepted value. RFC 7523 allows that; FAPI 2.0 does not. From the code; not run | FAPI 2.0 SP Final 5.3.2.1-8 (the issuer as the sole `aud`) |

FAPI-2 to FAPI-5 are listed under FAPI-1's entry today (it fails every module first); give each its own entry once FAPI-1 is fixed and the run shows which modules still fail. FAPI-4 and FAPI-5 conflict with today's defaults for non-FAPI clients (10-minute codes, endpoint audiences), so the fix is likely a per-client or per-tenant FAPI profile rather than a global change. The fixes belong in a Go PR (`internal/oauth`); this PR could not touch Go code because of a concurrent refactor.

**Case 9 (regressions).** `tests/conformance/regressions.py` compares the previous run's `summary.json` with this run's. A module that passed before (no problem, not an expected failure) and now fails, or no longer runs in a plan that still ran, is a regression. The nightly job (on `main` only) downloads the previous run's `conformance-results`, runs it, and opens an issue titled "Nightly OpenID conformance regression" or comments on the open one. The job now has `actions: read` and `issues: write`. `tests/conformance/test_conformance.py` (14 tests: `Regressions`, `Verdict`, `Files`) covers the comparison, the expected-failure verdict and the committed JSON files; the job runs it before the stack.

**First CI run.** The Nightly workflow already has `workflow_dispatch`; dispatch it on `main` after merge. The conformance job's timeout is now 150 minutes for the extra plans.

Checks: `actionlint` (v1.7.7) passes on all workflows; the harness tests pass. The suite image could not be pulled here (`registry.gitlab.com`'s CDN is blocked by the sandbox's network policy), and the auth image could not be built (Alpine's package CDN is blocked too), so **no plan ran**. Instead, the server binary ran on the host against Postgres and Redis in Docker, and the harness's own `seed()` ran against it: setup, admin step-up, the user and all seven clients succeeded, the `bcl`, `fapi` and `fapi2` rows store the back-channel URI, `dpop_required`, `require_pkce` and `id_token_signed_response_alg=PS256`, every plan config renders, and the FAPI-1 and FAPI-2 discovery facts above were checked against that server.

Left: the first nightly run (back-channel logout and FAPI results; triage any back-channel module failure, and give FAPI-2 to FAPI-5 their own entries); the OP fixes for FAPI-1 to FAPI-5; a human review of the REVIEW screenshots for certification.

## Fix 2026-12-18

The nightly conformance job has not run a plan since 2026-12-06 (issue #112 lists 53 modules as "did not run"). Cause, from the 2026-12-17 job log: `docker compose run runner` failed with `exec: "/ms-playwright-agent/venv/bin/python": no such file or directory`. The pinned `mcr.microsoft.com/playwright/python` image keeps Playwright in the system Python and has no such virtualenv, so the runner never started and `summary.json` was never written.

- `docker-compose.yml`: the runner entrypoint is `python3 -I -u conformance.py`.
- `runner.Dockerfile`: a build-time `import playwright.sync_api`, so an image whose layout moves again fails the build, not the nightly.
- `conformance.py`: a run with zero modules prints why and exits 1 (it already returned non-zero; now it says so).
- `nightly.yml`: the regression step skips the comparison when this run produced no module results, so a run that failed to start no longer files a "did not run" regression issue.

Not verified: the runner image could not be pulled here (no Docker daemon), so the first nightly after merge confirms the fix.

## Fix 2026-12-18 (2)

The first fix (#144) ran the runner on the image's system Python and added `python3 -I -c "import playwright.sync_api"` at build time. That check now fails with `ModuleNotFoundError: No module named 'playwright'`: the pinned `mcr.microsoft.com/playwright/python:v1.55.0-noble` image ships the browsers (`/ms-playwright`, chromium-1187) but no Python Playwright package in any interpreter (checked in the container: `pip list` has no playwright, no `/ms-playwright-agent`). The earlier note that the image "ships Playwright in the system Python" was wrong.

- `runner.Dockerfile`: creates `/opt/runner-venv` (`python3 -m venv --without-pip`, because the image has no `python3-venv`/ensurepip) and installs `playwright==1.55.0`, the version whose browsers the image holds, from `runner-requirements.txt` with `--require-hashes` (playwright, greenlet, pyee, typing-extensions). The build-time import now runs with the venv's python and is kept.
- `docker-compose.yml`: the runner entrypoint is `/opt/runner-venv/bin/python -I -u conformance.py`.
- Bump the base tag and the `playwright==` pin together; the import check does not catch a browser/package mismatch, only a missing package.

Verified: the image built locally with Docker (the sandbox proxy's CA was injected for pip, in a scratch copy of the context only); the build-time import passes; in the built image `playwright.sync_api` launches the image's Chromium (140.0.7339.16) headless under the venv's python. Not run: the plans themselves (`make conformance` needs the suite image and the release image), and the runner has no `--help` (it starts the suite), so no dry run of `conformance.py` was possible.

## Fix 2026-12-25

**The nightly job runs.** The conformance job of the 2026-12-24 nightly succeeded: 36 PASSED, 13 REVIEW, 11 WARNING, 3 SKIPPED and 45 FAILED over 108 modules. All 45 failures are FAPI 2.0 modules on the expected list, under FAPI-1 and FAPI-3.

**FAPI-1.** `private_key_jwt` accepts PS256 and ES256 besides the RS algorithms, and discovery lists them first. The key is chosen by the type the algorithm needs, and ES256 only with a P-256 key. RS256 stays accepted: refusing it is part of a FAPI profile, not a default.

**FAPI-2.** Every authorization response, a code or an error, carries `iss` (RFC 9207), and both discovery documents say so with `authorization_response_iss_parameter_supported`.

Tests: `TestAuthenticatePrivateKeyJWT_ModernAlgorithms` (also a stranger's key, a key of the wrong type, a P-384 key and ES384, all refused), `TestBuildAuthCodeRedirect`, `TestAuthorize_ErrorsAfterRedirectValidationGoToTheClient`, the discovery test in `handler_authorize_par_test.go`.

**Next:** read the first nightly after this lands, delete the modules that now pass from `expected-failures.json`, and give FAPI-3 to FAPI-5 their own entries.

**Behaviour for applications:** an additional `iss` parameter arrives at the callback. RFC 6749 §4.1.2 requires clients to ignore parameters they do not know.

## Fix 2026-12-25 (third pass)

**The nightly after FAPI-1 and FAPI-2** (run 51771583168): 65 PASSED, 17 REVIEW, 11 WARNING, 4 SKIPPED and 11 FAILED, against 45 FAILED the night before. The job still ended red, on one warning that no list covered (`…-refresh-token`). The eleven failures are no longer masked by client authentication, so each has its own cause:

| Module (`fapi2-security-profile-final-…`) | Cause | Now |
|---|---|---|
| `ensure-mismatched-dpop-jkt-fails`, `ensure-token-endpoint-fails-with-mismatched-dpop-proof-jkt`, `…-with-mismatched-dpop-jkt` | `dpop_jkt` was ignored, and so was a DPoP proof sent to PAR. RFC 9449 §10 and §10.1 require both of a server that supports DPoP and PAR | Fixed: the code is bound to the key and redeemed only with a proof signed by it |
| `ensure-holder-of-key-required` | A `dpop_required` client that sends no proof got `use_dpop_nonce` | Fixed: `invalid_dpop_proof`, still with a `DPoP-Nonce` for the retry |
| `dpop-negative-tests` | Two bad requests were accepted: a proof whose `jwk` header contains the private key, and a request with two `DPoP` headers, of which only the first was read (RFC 9449 §4.3) | Both refused. An `htm` in the wrong case is refused too, and an `htu` that spells out the default port is accepted (a suite warning) |
| `happy-flow` | The suite's second client pushes a `redirect_uri` with a query that the harness had not registered (inferred: PAR refused only that client) | Harness registers it |
| `user-rejects-authentication` | The module needs a refusal, and the seeded clients ask for no consent | Listed as a harness limit |
| `ensure-signed-client-assertion-with-RS256-fails`, `ensure-unsigned-authorization-request-without-using-par-fails`, `ensure-token-endpoint-fails-with-expired-auth-code`, `ensure-invalid-client-assertions-fail` | FAPI-1 (RS256), FAPI-3, FAPI-4, FAPI-5: stricter than the defaults for ordinary clients | Listed, each with its own reason |

`expected-failures.json` now holds those five modules instead of 53. The refresh-token warning is on `warnings-allowlist.json`: no refresh token is issued without `offline_access`.

`dpop_jkt` is carried by every path that ends in a code: the direct authorize, the consent challenge, the login round trip, the broker session and PAR. Tests: `TestAuthorizationCode_BoundToDPoPKey` (integration), `TestValidateProof_RefusesPrivateKeyAndMethodCase`, `TestEnforceDPoPNonce_RequiredNoNonce_Issues400`.

The nightly workflow takes `conformance_only` when it is started by hand, so a branch can run just this job.

**Left:** the FAPI client profile (RS256 refusal, PAR only, 60-second codes, issuer-only `aud`), which is optional; a human review of the REVIEW screenshots for certification.
