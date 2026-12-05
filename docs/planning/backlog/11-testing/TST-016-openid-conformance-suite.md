# TST-016: No OpenID Foundation conformance testing (OIDC OP Basic, Config, Dynamic, logout profiles; FAPI 2.0 later)

| Field | Value |
|---|---|
| Status | 🟨 Partial (case 6 blocked on the back-channel notifier; case 8 FAPI 2.0; case 9 issue-on-regression; the first CI run of the nightly job) |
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
| 6 | Plan `oidcc-backchannel-rp-initiated-logout` | **blocked**: `NewBackchannelLogoutNotifier` is unwired (`oauth/service_backchannel_logout.go:51` has no production caller). Track until it is wired | ⬜ Todo |
| 7 | Variants: `client_secret_post`, `private_key_jwt`; `response_mode=query` and `form_post` (if advertised) | PASSED | ✅ Done (form_post not advertised) |
| 8 | Later: `fapi2-security-profile-final` (PAR + DPoP or mTLS + PKCE) | PASSED or a gap list | ⬜ Todo |
| 9 | Conformance results are exported as JUnit and attached to the release; regressions open an issue | — | 🟨 Partial (JUnit + HTML uploaded nightly; no auto-issue) |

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

