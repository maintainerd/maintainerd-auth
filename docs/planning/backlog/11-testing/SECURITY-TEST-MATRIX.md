# Security test matrix: maintainerd-auth

**Cell legend:** ✅ Deep (negative and abuse cases; deleting the guard fails a test) · 🟨 Shallow or partial · ⬜ Missing
**Status legend:** `⬜ Todo` · `🟨 Partial` · `✅ Done`

**Rules for reading the columns:**
- The Integration and E2E tiers currently contain **no real-stack tests**. Integration is sqlmock or miniredis and partly fails to compile. E2E tests stub handlers. Neither tier runs in CI (see COVERAGE-MATRIX.md). A cell is therefore only 🟨 when a tagged test touches the real control at all; otherwise it is ⬜.
- All paths are relative to `maintainerd-auth/` unless prefixed.
- `internal/platform/jwt/token_type.go` and its `_test.go` are permission-blocked, so the token-`typ` and issuer-allow-list implementations were not assessed directly. Their behaviour is judged only through readable callers and tests.

## Matrix

| # | Control | Unit | Integration | E2E | Fuzz / Property | Evidence | Ticket | Status |
|---|---|---|---|---|---|---|---|---|
| 1 | Token signature / `alg` allow-list | ✅ | ⬜ | ⬜ | ⬜ | `jwt_test.go:467` (HS256), `:490` (RS384), `:150` (tampered). **PS384/PS512 never presented** (`jwt.go:1099`). | TST-007 | 🟨 |
| 2 | `kid` resolution / rotation | ✅ | ⬜ | ⬜ | ⬜ | `jwt_test.go:441` (unknown kid), `:1166` (retired key) | TST-007 | ✅ |
| 3 | `iss` allow-list | ⬜ (not verifiable) | ⬜ | ⬜ | ⬜ | `validateIssuerClaim` is in a blocked file. The readable tests only *register* issuers (`jwt_test.go:52-62`) and never present a foreign one. | TST-007 | ⬜ |
| 4 | `aud` (resource server audience) | 🟨 | ⬜ | ⬜ | ⬜ | Only non-empty is checked (`jwt.go:1168`). The management gate checks a different audience (`management_client_middleware_test.go`). No test asserts that a token for API A is refused by API B. | TST-007 | 🟨 |
| 5 | `exp` / `nbf` / leeway | ⬜ | ⬜ | ⬜ | ⬜ | **No test validates an expired access token.** `jwt_test.go` and `jwt_middleware_test.go` use `Add(-…)` only for `iat`. The 30 s leeway boundary (`jwt.go:51,1090`) is untested. | TST-007 | ⬜ |
| 6 | Token type (`typ`/`token_type`); ID-token vs access-token confusion | 🟨 | ⬜ | ⬜ | ⬜ | `JWTAuthMiddleware` rejects id, refresh and unlabelled tokens (`jwt_middleware_test.go:255`). **`MultiIssuerAuthMiddleware`'s first-party branch calls `ValidateTokenWithContext`, not the access-typed validator** (`multi_issuer_middleware.go:107`), and is 0 % covered. Step-up challenge and logout tokens are never presented as bearers. | TST-004, TST-007 | 🟨 |
| 7 | DPoP (proof, `ath`/`htu`, nonce, binding) | ✅ | ⬜ | ⬜ | ⬜ | `platform/dpop` at 96.8 %. `dpop_binding_test.go` (bound token as Bearer, from cookie, no proof). `service_token_dpop_binding_test.go:55` (refresh key mismatch burns the family). `repository_oauth_dpop_nonce.ConsumeNonce` is 0 %. | TST-012, TST-019 | 🟨 |
| 8 | Refresh rotation and reuse detection | 🟨 | ⬜ | ⬜ | ⬜ | Rotation success is tested (`service_token_test.go:982`). **The reuse test asserts only the error text; family revocation is not asserted** (`:860-886`). `RevokeByFamily` SQL is checked only through sqlmock. | TST-002, TST-012 | 🟨 |
| 9 | Auth code single-use | 🟨 | ⬜ | ⬜ | ⬜ | The `Used` flag is rejected (`service_token_test.go:330`). **The replay revocation call and the concurrent `MarkUsed` conflict path (`service_token.go:189-190,269-274`) are unasserted.** The `MarkUsed` conditional UPDATE has never run on Postgres. | TST-002, TST-012 | 🟨 |
| 10 | PKCE (S256, required for public clients, downgrade) | 🟨 | 🟨 pure fn | ⬜ | ⬜ | Missing verifier, public client without challenge, and mismatch are tested (`service_token_test.go:177,248,459`). **The downgrade guard (verifier sent without a challenge, `service_token.go:261`) has no test.** `tests/integration/oauth_pkce_test.go` only calls `crypto.*`. | TST-002 | 🟨 |
| 11 | `redirect_uri` exact match | ✅ | ⬜ | ⬜ | ⬜ | `redirect_match_test.go:19-100`: prefix, subdomain, suffix-domain, scheme, loopback port, path and query. Token-endpoint binding at `service_token_test.go:430`. No fuzz target. | TST-019 | 🟨 |
| 12 | Open redirect (post-logout, `return_to`, SAML RelayState) | ✅ | ⬜ | ⬜ | ⬜ | Logout URI type filter (`service_session_test.go:325-414`). SAML redirect (`service_saml_test.go:60`). Identity SPA `oauthRedirect.test.ts` negatives. | TST-015 | 🟨 |
| 13 | `state` / `nonce` | 🟨 | ⬜ | ⬜ | ⬜ | `state` cannot inject query parameters or a fragment (`service_authorize_test.go`), and nonce is placed in the id_token. **The SPA state-mismatch branch is untested** (identity `oauthFlow.ts:96`). **The upstream IdP nonce-mismatch check is untested** (`idp/service_federation.go:1143`). | TST-005, TST-022 | 🟨 |
| 14 | CORS | ✅ | 🟨 shallow | ⬜ | ⬜ | `cors_test.go`, `cors_registered_test.go:47` ("WITHOUT credentials"), `client/cors_origins_test.go:173` (real resolver). There is **no real-browser cross-origin test**, which is the owner's main pain. | TST-015 | 🟨 |
| 15 | CSRF (double-submit, bearer exemption) | ✅ | 🟨 shallow | ⬜ | ⬜ | `csrf_test.go`, `csrf_bearer_test.go`. **The frontend CSRF wiring has zero tests** (`web/identity/src/services/api/client.ts:60-67`). | TST-022 | 🟨 |
| 16 | Cookie flags (`Secure`, `HttpOnly`, `SameSite`, `__Host-`) | ✅ | ⬜ | ⬜ | ⬜ | `platform/cookie/*_test.go`. No test inspects real `Set-Cookie` headers from login. | TST-014 | 🟨 |
| 17 | Session fixation / revocation propagation | 🟨 | ⬜ | ⬜ | ⬜ | `session_middleware_test.go` (a token with no `sid` is rejected); reset revokes sessions (`service_reset_password_test.go:559`). **No fixation test.** `repository_user_session` is 0 %. | TST-017 | 🟨 |
| 18 | Login enumeration | 🟨 | ⬜ | ⬜ | ⬜ | Forgot-password timing test (`service_forgot_password_timing_test.go:48`). **The magic-link tests *pin* an enumeration oracle** ("no account found…", `handler_magic_link_test.go:137-147`, `service_magic_link_test.go:153`). | TST-001 | 🟨 |
| 19 | Lockout | ⬜ | ⬜ | ⬜ | ⬜ | **`mockLockoutRepo.isLockedResponse` is never set to true**, so the gate at `service_login.go:1453` never runs. `repository_user_lockout` is 0 %. A store error fails open (`:1450-1451`), and that is unpinned. | TST-001 | ⬜ |
| 20 | Password reset / magic-link token single-use and expiry | 🟨 | ⬜ | ⬜ | ⬜ | Expired and revoked tokens are tested (`service_reset_password_test.go:173,191`; `service_magic_link_test.go:352`). **The tenant binding (`service_reset_password.go:138`) is untested.** A nil `ExpiresAt` is pinned as never expiring (`:523`). No concurrent redemption test. | TST-010, TST-012 | 🟨 |
| 21 | MFA bypass paths | 🟨 | ⬜ | ⬜ | ⬜ | The login MFA policy matrix is deep (`service_login_test.go:1509-1912`). **These are 0 %:** `VerifySMS`, `VerifyEmailOTP`, `VerifyFactor`, `SelfResetMFA`, `AdminResetMFAMethod`, `webauthn_challenge.Consume`. | TST-009 | 🟨 |
| 22 | TOTP replay | ✅ | ⬜ | ⬜ | ⬜ | `service_mfa_test.go:593` uses a mocked `accepted=false`. `MarkStepUsed` atomicity is checked only through sqlmock. | TST-012 | 🟨 |
| 23 | Step-up (acr, freshness) | 🟨 | ⬜ | ⬜ | ⬜ | acr=1 vs acr=2 per route is deep (`iam/routes_stepup_test.go:126`, `tenant/routes_test.go:92`, `user/routes_test.go:107`). **The freshness branch is untested** (`jwt_middleware.go:257`). | TST-007 | 🟨 |
| 24 | Tenant isolation / IDOR on every resource | 🟨 | 🟨 sqlmock regex (3 finders) | ⬜ stub | ⬜ | Cross-tenant tests exist in oauth, iam, client, tenant, user and idp. **webhook, invite, authevent, notifier, dashboard and event have 0**; branding, mfa and auditlog have 1 (grep count). Handler mocks ignore `tenantID` (`invite/handler_invite_test.go:63-76`). | TST-013 | 🟨 |
| 25 | Permission middleware on every route (route-table) | 🟨 | ⬜ | ⬜ | ⬜ | Per-package route tests exist for iam, tenant, user, client, mfa and dashboard. **There is no router-wide table.** The first-party boundary test only checks `len(mws)==0` (`first_party_boundary_test.go:83`). | TST-008 | 🟨 |
| 26 | First-party / management client gates | ✅ middleware · 🟨 wiring | ⬜ | ⬜ | ⬜ | `first_party_middleware_test.go:87,155`, `management_client_middleware_test.go`. The router wiring is only proxy-tested. | TST-008 | 🟨 |
| 27 | IAM deny precedence and wildcard semantics | ✅ | ⬜ | ⬜ | ⬜ | `policy_evaluator_test.go:5-50,126,194`. **No property test**; `wildcardMatch` is not fuzzed. | TST-018 | 🟨 |
| 28 | Privilege escalation via role/policy assignment | 🟨 | ⬜ | ⬜ | ⬜ | Service level: `client/service_client_test.go` ("an actor cannot grant a role carrying a permission they do not hold"), `iam/role_service_actor_test.go`, and "regular tenant member cannot assign owner". **The `repository_grant_authority` SQL and `handler_client_role` are 0 %.** | TST-018 | 🟨 |
| 29 | Federation: upstream id_token validation | 🟨 | ⬜ | ⬜ | ⬜ | `validateOIDCToken` is tested only for discovery failure, empty client, garbage token and happy path (`service_federation_test.go:1729-1817`). No wrong-aud/iss/exp/key test. `exchangeUpstreamCode` is 0 %. | TST-005 | 🟨 |
| 30 | Federation: token federation (Mode B) and workload exchange | ⬜ | ⬜ | ⬜ | ⬜ | **0 %:** `ExchangeWorkloadToken`, `MultiIssuerAuthMiddleware`, `ResolveFederatedPrincipal`, `validateAudience`. Only the helpers are tested. | TST-004 | ⬜ |
| 31 | `email_verified` linking | ✅ | ⬜ | ⬜ | ⬜ | `resolveFederatedEmailVerified` (`service_federation_test.go:2858-2874`), SAML presence check (`service_saml_test.go:109`), account-link request expiry and conflict. `ResolveBrokerUser` is 0 %. | TST-005 | 🟨 |
| 32 | SAML XSW / signature / replay (ACS) | ⬜ | ⬜ | ⬜ | ⬜ | **`HandleSAMLResponse` is 0 %** and only mocked (`handler_federation_test.go:111`). SLO signatures are deep (`saml_slo_test.go`). RelayState single-use is tested (`service_saml_test.go:163`). | TST-003 | ⬜ |
| 33 | Webhook, JWKS, IdP and back-channel SSRF | 🟨 | ⬜ | ⬜ | ⬜ | URL and literal-IP tables (`webhook/security_url_test.go:74`, `oauth/client_assertion_security_test.go:115-139`). **All four dial-time guards are 0 %**: `webhook/deliver_client.go:44`, `oauth/client_jwks.go:63`, `idp/http_client.go:65`, `federation/http_client.go:65`. `isDeliverableLogoutURI` is 0 %. The denylists differ: JWKS deliberately allows loopback (`client_jwks.go:38-44`). | TST-006 | 🟨 |
| 34 | Rate limiting | ✅ | ⬜ | ⬜ | ⬜ load | `rate_limit_test.go` (per-IP, per-path, TTL not refreshed, tenant overrides). No 429 + `Retry-After` end-to-end test. The k6 script is not in CI. | TST-014, TST-026 | 🟨 |
| 35 | Secrets at rest (encryption) | 🟨 | ⬜ | ⬜ | ⬜ | `crypto/encrypt_test.go`; `encryption_test_setup_test.go` in client, webhook and notifier. No raw-row check that columns are ciphertext. | TST-025 | 🟨 |
| 36 | Log redaction | 🟨 | ⬜ | ⬜ | 🟨 `FuzzLogSafe` | `TestPIIRedactHandler_NeutralizesInjection`, `TestRedactedOTP_DefaultRedacts`, `amqp_redact_test.go`, invite token never in the audit payload. No flow-level log capture. | TST-025 | 🟨 |
| 37 | Setup / bootstrap one-time lock | ✅ | ⬜ | ⬜ | ⬜ | `service_setup_test.go:54,98,616`, `service_setup_lock_test.go`, gRPC bootstrap token (`grpc_interceptors_test.go:369-395`). No concurrent-setup race test. | TST-012 | 🟨 |
| 38 | gRPC per-method authz | ✅ | 🟨 bufconn | ⬜ | ⬜ | Default-deny (`grpc_interceptors_test.go:358`), control-policy coverage both ways (`grpc_control_policy_coverage_test.go`), contract fully served (`grpc_contract_test.go`). | TST-021 | ✅ |
| 39 | gRPC mTLS / cert binding | ✅ | ⬜ | ⬜ | ⬜ | `grpc_cert_binding_test.go:56-124`, `TestGRPCTLSConfig`. There is no real TLS handshake test against a running listener. | TST-021 | 🟨 |
| 40 | Controlled-mode (orchestrated) invariants | ✅ | ⬜ | ⬜ | ⬜ | `grpc_surface_split_test.go`, `handler_setup_bootstrap_test.go:29`, `grpc_onbehalfof_test.go`. **No core↔auth contract test, and the proto copies have drifted** (10 shared files differ). | TST-021 | 🟨 |

**Summary:** of 40 controls, the Unit column has ✅ 17 · 🟨 18 · ⬜ 5. Integration has 0 real tests. E2E has 0 real tests. Fuzz/Property has 1 partial (`FuzzLogSafe`) among the controls listed; the other 3 fuzz targets cover adjacent helpers.

## Guard mutation check

For each line: would at least one current test fail if the guard were deleted or neutered? These verdicts come from reading the tests, not from running a mutation tool (that is TST-020).

| # | Guard (file:line) | Mutation | Would a test fail? | Evidence | Ticket | Status |
|---|---|---|---|---|---|---|
| 1 | `internal/authn/service_login.go:1453` `if locked { return … }` | delete the branch | **No** | `isLockedResponse` is declared (`service_login_lockout_test.go:19`) and never set to `true`. No test expects "temporarily locked". | TST-001 | ⬜ Todo |
| 2 | `internal/oauth/service_token.go:407` `RevokeByFamily` on refresh reuse | delete the call | **No** | `service_token_test.go:860-886` asserts only `oerr.Description` contains "revoked". `revokedFamilies` is asserted only by the DPoP test (`service_token_dpop_binding_test.go:69`). | TST-002 | ⬜ Todo |
| 3 | `internal/oauth/service_token.go:189-190` revoke tokens minted from a replayed code | delete both calls | **No** | `service_token_test.go:330-357` asserts only the description. `TestRevokeTokensIssuedFromCode` calls the helper directly (`service_token_code_index_test.go:89`), not via `Exchange`. | TST-002 | ⬜ Todo |
| 4 | `internal/oauth/service_token.go:261-264` PKCE downgrade (verifier without challenge) | delete | **No** | No sub-test sends `code_verifier` for a challenge-less code. The one confidential no-challenge test asserts conditionally (`if oerr != nil {…}`, `service_token_test.go:239-242`). | TST-002 | ⬜ Todo |
| 5 | `internal/oauth/service_token.go:217` redirect_uri binding | delete | Yes | `service_token_test.go:430` "redirect URI mismatch" | — | ✅ Done |
| 6 | `internal/oauth/service_token.go:206` code→tenant binding | delete | Yes | `service_token_test.go:413` asserts "not issued to this tenant" | — | ✅ Done |
| 7 | `internal/platform/jwt/jwt.go:1094-1104` RSA/PSS/other alg gate | delete the outer `else` | Yes | `jwt_test.go:467` (HS256) | — | ✅ Done |
| 8 | `internal/platform/jwt/jwt.go:1099` `method != PS256` | delete | **No** | No PS384 or PS512 token is ever presented. | TST-007 | ⬜ Todo |
| 9 | `exp` enforcement in `jwt.go:1089-1092` (parser defaults) | add `jwtlib.WithoutClaimsValidation()` | **No** | No expired access token is validated in `jwt`, `middleware` or `oauth` access-token paths. The expired cases elsewhere are client assertions or stored rows. | TST-007 | ⬜ Todo |
| 10 | `internal/platform/jwt/jwt.go:1181` `validateIssuerClaim` | return nil | **Unknown** | The implementation and its test file are permission-blocked. The readable tests never present a foreign `iss`. | TST-007 | ⬜ Todo |
| 11 | `internal/platform/middleware/jwt_middleware.go:113` access-token-typed validation | swap to `ValidateTokenWithContext` | Yes | `jwt_middleware_test.go:255` (id, refresh and unlabelled are rejected) | — | ✅ Done |
| 12 | `internal/platform/middleware/multi_issuer_middleware.go:107` first-party branch validation | delete the branch | **No** | `MultiIssuerAuthMiddleware` is 0 % covered. The branch already uses the *untyped* validator. | TST-004 | ⬜ Todo |
| 13 | `internal/platform/middleware/jwt_middleware.go:257` step-up freshness | delete | **No** | `TestRequireStepUp` (`jwt_middleware_test.go:314`) never sets `Iat`. Route step-up tests mint fresh tokens. | TST-007 | ⬜ Todo |
| 14 | `internal/server/router.go:282` `cookieAuth.Use(RequireFirstPartyClient…)` | delete the line | **No** | `first_party_boundary_test.go:83` fails only when `len(mws)==0`. CSRF (`router.go:274`) and the route-level JWT keep `mws>0`. | TST-008 | ⬜ Todo |
| 15 | `internal/authn/service_reset_password.go:138` user tenant == client tenant | delete | **No** | No sub-test has `user.TenantID != client tenant`. Only the success case sets `TenantID: 5` on both (`service_reset_password_test.go:636,647`). | TST-010 | ⬜ Todo |
| 16 | `internal/idp/service_federation.go:1143` upstream nonce mismatch | delete | **No** | No test references "nonce mismatch". `exchangeUpstreamCode` is 0 %. | TST-005 | ⬜ Todo |
| 17 | `internal/idp/service_saml.go:149` `ParseResponse(r, []string{rs.RequestID})` and `saml_provider.go:243` `AllowIDPInitiated:false` | pass `nil` / set `true` | **No** | `HandleSAMLResponse` is 0 % and only mocked. | TST-003 | ⬜ Todo |
| 18 | `internal/webhook/deliver_client.go:66` pinned-dial unsafe-IP check | delete the loop | **No** | `pinnedSafeDialContext` is 0 %. `security_url_test.go` covers only registration-time validation. | TST-006 | ⬜ Todo |
| 19 | `internal/oauth/client_jwks.go:81` dial-time CIDR check | delete | **No** | `clientJWKSResolveAndValidate` is 0 %. | TST-006 | ⬜ Todo |
| 20 | `internal/federation/service_workload_exchange.go:125` `ExchangeWorkloadToken` (signature, issuer, audience, subject match) | any guard | **No** | The function is 0 %. Only the sub-helpers are tested (`security_workload_exchange_test.go`). | TST-004 | ⬜ Todo |
| 21 | `internal/iam/policy_evaluator.go:79` explicit deny | delete the case | Yes | `policy_evaluator_test.go:21` "explicit deny wins", `:126` | — | ✅ Done |
| 22 | `internal/client/redirect_match.go:40` exact match (vs prefix) | change to `HasPrefix` | Yes | `redirect_match_test.go:24-33` ("/callback/extra") | — | ✅ Done |
| 23 | `internal/platform/middleware/cors.go:61` reflect only allow-listed/registered origins | always reflect | Yes | `cors_registered_test.go:56` "an unregistered origin is denied" | — | ✅ Done |
| 24 | `internal/mfa/service_mfa.go:451` TOTP replay (`!accepted`) | delete | Yes | `service_mfa_test.go:593` "replay rejected without error" | — | ✅ Done |
| 25 | `internal/server` gRPC default-deny for unlisted app methods | allow unlisted | Yes | `grpc_interceptors_test.go:358` | — | ✅ Done |

**Result:** 9 of 25 guards are caught, 15 are not, and 1 cannot be determined. All 15 uncaught guards are authentication, token, or federation controls.

## Re-audit 2026-11-28

Measured, not read: each guard was disabled in a mutated copy of its file in the scratchpad and the owning package's tests run with `go test -overlay … -p 1 -count=1` (`GOMAXPROCS=2`). The real repo was never edited. KILLED = a test failed; SURVIVED = the whole package stayed green. 44 guards, 1 build retry (M39 → M39b).

**Result: 31 killed, 13 survived.**

| # | Guard (file:line) | Verdict | Ticket |
|---|---|---|---|
| M01 | `oauth/service_token.go:167` code reuse | Killed | — |
| M02 | `:196` code expiry | Killed | — |
| M03 | `:202` code client binding | Killed | — |
| M04 | `:206` code tenant binding | Killed | — |
| M05 | `:217` redirect_uri binding | Killed | — |
| M06 | `:243` PKCE required for public client | Killed | — |
| M07 | `:252` PKCE verifier check | Killed | — |
| M08 | `:261` PKCE downgrade | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-002 |
| M09 | `:316` audience swap at token request | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-028 |
| M10 | `:320` code's audience carried into the credential | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-028 |
| M11 | `:390` refresh reuse branch | Killed | — |
| M12 | `:407` refresh reuse revokes family | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-002 |
| M13 | `:419` refresh client binding | Killed | — |
| M14 | `:423` refresh tenant binding | Killed | — |
| M15 | `:434` refresh DPoP proof required | Killed | — |
| M16 | `:440` refresh DPoP key match | Killed | — |
| M17 | `:492` refresh scope subset | Killed | — |
| M18 | `:740` revoke: credential belongs to caller | Killed | — |
| M19 | `:910` introspection cross-tenant caller | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-013 |
| M20 | `oauth/authentication.go:59` client secret | Killed | — |
| M21 | `oauth/service_authorize.go:336` redirect_uri validation | Killed | — |
| M22 | `client/redirect_match.go:40` exact match | Killed | — |
| M23 | `jwt/token_type.go:68` access-token type | Killed | — |
| M24 | `jwt/jwt.go:1181` issuer allow-list (was "Unknown", row 10) | Killed | TST-007 |
| M25 | `jwt/jwt.go:1141` JTI denylist | Killed | — |
| M26 | `jwt/jwt.go:1095` RS256 pin | Killed | — |
| M27 | `middleware/jwt_middleware.go:121` DPoP binding call (also checked across server, iam, idp, secpolicy, dashboard, user) | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-007 |
| M28 | `middleware/csrf.go:79` double-submit compare | Killed | — |
| M29 | `middleware/permission_middleware.go:31` | Killed | — |
| M30 | `middleware/first_party_middleware.go:81` `aud == client_id` (also server, user) | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-008 |
| M31–M34 | `dpop/dpop.go:154/159/176/194` htm, htu, ath, replay | Killed (all 4) | — |
| M35 | `authn/service_login.go:1453` lockout (also server) | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-001 |
| M36 | `iam/service_role.go:205` role tenant | Killed | — |
| M37 | `iam/service_role.go:958` permission↔role tenant | Killed | — |
| M38 | `iam/service_api.go:155` API tenant | Killed | — |
| M39b | `mfa/service_mfa.go:865` `AdminResetMFA` target tenant | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-009 |
| M40 | `federation/service_workload_exchange.go:211` client tenant | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-004 |
| M41 | `webhook/handler_subscription.go:128` event-type tenant | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-013 |
| M42 | `client/repository_client.go:90` tenant predicate | Killed | — |
| M43 | `iam/grpc_helpers.go:215` gRPC principal tenant | Killed | — |
| M44 | `server/adapters_middleware.go:137` `toAuthUser` role tenant filter | ~~Survived~~ → Killed 2026-12-02 (see Re-check) | TST-013 |

Rows 1, 2 and 4 of the 2026-10-15 table are confirmed by measurement. Row 10 is now resolved: the issuer allow-list is guarded (M24 killed).

## Re-check 2026-12-02 (tests-only pass, TST-001…010, TST-028)
Measured the same way as the re-audit: each surviving guard was disabled in a mutated copy via `go test -overlay`, and the whole owning package was run with `GOMAXPROCS=2 -p 1 -count=1`. Every package listed was green unmutated. The verdict cells above were updated in place. "Killed by" names the test that fails.

| # | Before this pass | Now | Killed by |
|---|---|---|---|
| M08 PKCE downgrade | Survived | **Killed** | `oauth` `TestExchangeAuthorizationCode_PKCEDowngradeRefused` |
| M09 audience swap | Survived | **Killed** | `oauth` `TestExchangeAuthorizationCode_MintedClaims` |
| M10 code audience carried | Survived | **Killed** | `oauth` `TestExchangeAuthorizationCode_MintedClaims`, `TestExternalClientRoundTrip_TokenThenUserInfo` |
| M12 refresh reuse revokes family | Survived | **Killed** | `oauth` `TestExchangeRefreshToken_ReuseRevokesFamily` |
| M19 introspection cross-tenant | Survived. The existing subtest used a foreign `iss` and an unknown client, so it went inactive for other reasons. | **Killed** | `oauth` `TestIntrospect_TokenOfAnotherTenantsClientIsInactive` |
| (old row 3) code-replay revocation | Survived | **Killed** | `oauth` `TestExchangeAuthorizationCode_ReplayRevokesIssuedTokens` |
| M27 DPoP binding call in `JWTAuthMiddleware` | Survived | **Killed** | `middleware` `TestJWTAuthMiddleware_EnforcesDPoPBinding` |
| M30 first-party `aud == client_id` | Survived | **Killed** | `middleware` `TestRequireFirstPartyClient_RefusesTokenAddressedToAnAPI` |
| M35 lockout deny branch | Survived at re-audit; already killed on HEAD by AUN-013's `TestLoginPublic_LockoutBudgetSharedAcrossUsernameAndEmail` | Killed | (existing) |
| M35b typed-identifier pre-lookup gate | Survived | **Killed** | `authn` `TestLoginPublic_LockedIdentifierRefusedBeforePasswordCheck` |
| M39b `AdminResetMFA` tenant | Survived | **Killed** | `mfa` `TestMFAService_AdminReset_CrossTenantRefused` |
| M39c `AdminResetMFAMethod` tenant | not measured | **Killed** | same |
| M40 WIF client tenant | Survived | **Killed** | `federation` `TestExchangeWorkloadToken_ClientTenantMustMatchFederation` |
| M41 / M41b webhook subscription add / remove tenant | Survived | **Killed** | `webhook` `TestSubscriptionHandler_ForeignTenantEventTypeIsNotFound` |
| M44 `toAuthUser` role tenant filter | Survived | **Killed** | `server` `TestToAuthUser_KeepsOnlyTheRequestTenantsRoles` |
| (old row 8) PS384/PS512 gate | Survived | **Killed** | `jwt` `TestValidateToken_RejectsOtherAlgorithms` |
| (old row 9) `exp` enforcement | Survived | **Killed** | `jwt` `TestValidateToken_ExpiryAndNotBefore` |
| (old row 15) reset link tenant | Survived | **Killed** | `authn` `TestResetPassword_LinkFromAnotherTenantIsRefused` |
| (old row 16) upstream nonce mismatch | Survived | **Killed** | `idp` `TestExchangeUpstreamCode_Nonce` |
| (old rows 18, 19 + idp/federation) four dial-time SSRF guards | Survived (0 %) | **Killed** | `TestPinnedSafeDialContext_…`, `TestClientJWKSResolveAndValidate_…`, `TestResolveAndValidate_…`, `TestFederationResolveAndValidate_…` |

Still uncovered from the old table: rows 12 (`MultiIssuerAuthMiddleware`), 13 (step-up freshness), 14 (router-level first-party wiring) and 17 (SAML ACS).

**New finding from this pass:** the IdP and federation dial guards let `[::]` (IPv6 unspecified) through, and on Linux that connects to the local host. Verified with a probe against a `[::1]` listener; see TST-006. It is not fixed here (tests-only), and the committed dial tables omit `[::]` until the fix lands.

Packages run green unmutated after this pass: `oauth`, `platform/middleware`, `platform/jwt`, `authn`, `mfa`, `federation`, `idp`, `webhook`, `server`, `app`.

# Matrix updates (tst2 pass)

## SECURITY-TEST-MATRIX.md

- Row 32 (SAML XSW / signature / replay, ACS): Unit ⬜ → ✅. `internal/idp/service_saml_acs_test.go` drives `HandleSAMLResponse` with real signed Responses: unsigned, other key, post-signing edit, five XSW layouts, comment injection, InResponseTo / IdP-initiated, Audience/Recipient/Destination/Issuer, conditions, EncryptedAssertion, RelayState replay / purpose / tamper / cross-IdP, inactive IdP. Status ⬜ → 🟨 (fuzz TST-019 open; RelayState single-use is check-then-set, so a concurrent replay passes: BUG, pinned by a skipped test).
- Guard mutation row 17 (`ParseResponse(r, []string{rs.RequestID})` / `AllowIDPInitiated:false`): ✅ Done. Both mutants and skipping `enforceRelayStateSingleUse` fail `TestHandleSAMLResponse_*`.
- Row 24 (Tenant isolation): Integration "🟨 sqlmock regex (3 finders)" → "🟨 real Postgres: cross-tenant FK rejection (4 join tables + `ClientRepository.Create`) and two `…AndTenantID` finders" (`tests/integration/repository`).
- Rows 7–10 (code / refresh single-use): add Integration 🟨. `TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner` (20 racers, 1 winner) and `TestExternalClientRoundTrip` (replayed code → `invalid_grant`, first access token revoked; refresh rotation) on real Postgres/Redis.
- Rows 18–19 (lockout): add Integration 🟨. `TestLockoutRecordFailure_ConcurrentAttemptsLockOnce` (JustLocked once, no lost attempt, per-tenant key).
- New finding row (or note under the re-check): RFC 7591 `/oauth/register` 500s on Postgres (`oauth.Client` writes NULL `require_pkce`, nil `client_uuid`). Pinned by the skipped `TestDynamicClientRegistration_PersistsOnPostgres`.

## COVERAGE-MATRIX.md

- "Integration tier compile check": now **all packages build** (`go vet -tags integration,e2e ./tests/...` clean).
- "Do integration/e2e run in CI?": **Yes.** `ci.yml` jobs `integration` (testcontainers Postgres 17 + Redis 7, `-race`, `-p 1`) and `e2e`. Not yet required checks.
- "What the integration and e2e tiers actually are", `tests/integration/` row: replace with "Real Postgres 17 + Redis 7 via `tests/integration/harness` (testcontainers-go). No sqlmock/miniredis (CI guard). Root: migrations idempotent, discovery issuer, one-shot setup, external-client round trip, real-router auth chain. `repository/`: tenant FK, tenant-scoped finders, `MarkUsed` and lockout concurrency. `cache/`: real Redis."
- `internal/platform/runner` and `internal/platform/database/migration`: "Has integration tests" ⬜ → ✅. Every migration is applied to a fresh Postgres on each integration run and re-run as a no-op.
- `internal/idp`: note that `HandleSAMLResponse` is now covered (signature, XSW, binding, RelayState paths; provisioning tail still via mocks).
- `internal/authn` `repository_user_lockout.go`: `IsLocked`, `RecordFailure` and `ClearLockout` covered by the integration tier (`ResetExpiredLockouts` still 0 %).

**Lead note 2026-12-03:** both BUGs above are closed on main: RelayState single-use was already atomic (IDP-027, SetSessionNX) and its race test is un-skipped; DCR on Postgres fixed in c583fc24 and its integration test un-skipped. The full integration tier passes on Postgres 17 + Redis 7.

# Matrix updates — testing sweep 3

## COVERAGE-MATRIX.md
- Header "Do integration/e2e run in CI?": both run; e2e is now a REAL tier (production routers on the testcontainers harness), not stub handlers. Both feed the single required check `CI gate` (admin must mark it required).
- "What the integration and e2e tiers actually are", `tests/e2e/` row: replace with "Production public/internal routers on `tests/integration/harness` (Postgres 17, Redis 7). go-oidc + x/oauth2 RP (code + PKCE, id_token via JWKS, at_hash, userinfo), refresh rotation/grace/family revocation, RFC 7009, client_secret_basic/post, private_key_jwt, introspection, security headers, hosted-login cookies + CSRF + logout, lockout and 429, account session revocation, cross-site SPA CORS, redirect_uri look-alikes, RP-initiated logout, device flow, discovery. CI guard against stub routers."
- Unit-tier hygiene: "Native fuzz targets": 4 → 16 (adds FuzzMRNParse, FuzzRedirectMatch, FuzzValidateRegisteredRedirectURI, FuzzNormalizeOrigin, FuzzValidateJWT, FuzzSAMLResponse, FuzzScopeParse, FuzzDPoPProof, FuzzSignedURL, FuzzPKCEVerifier, FuzzWildcardMatch, FuzzSafeDial). "Property-based": 0 → 4 properties in `iam` (stdlib math/rand, 10k cases each). Unconditional `t.Skip`: the OTP-error skip is gone; 4 skips are BUG pins (2 unit, 2 e2e).
- Per-package numbers re-measured 2026-12-03 (unit tier, `go test -cover`, one package at a time): jwt 91.1, middleware 85.7, dpop 96.8, crypto 89.1, mrn 98.0, signedurl 97.6, cookie 86.6, security 74.2, cache 84.5, logging 76.7, config 87.7, oauth 80.7, authn 84.5, mfa 71.1, iam 94.9, client 86.0, idp 79.9, federation 54.9, server 77.3, user 80.1, tenant 85.0, webhook 73.5, invite 44.3, event 19.9, dashboard 20.0, auditlog 36.5. These are now the CI floors (minus one point) in `.github/coverage-floors.txt`.
- `internal/platform/mrn`, `signedurl`, `dpop`, `crypto` rows: add "fuzz target" to depth.
- `internal/server` row: add "golden route authz table + 6 invariants (`route_authz_table_test.go`)"; Codecov now measures it.
- `internal/client` `repository_grant_authority.go`: covered on real Postgres (`TestGrantAuthority_ActorAndRolePermissions`).

## SECURITY-TEST-MATRIX.md
- Guard mutation table: the curated runner `scripts/mutation_guards.py` (nightly `mutation-guards`, `make mutation`) now re-checks M08, M12, M13, M14, M15, M16, M30, M40, RSA-PSS PS256-only, issuer allow-list, CSRF comparison and DPoP jti replay on every nightly run; all 12 KILLED locally. Row 14 (`router.go` first-party `Use`): KILLED by the golden table and `TestRouteAuthz_SelfServiceIsFirstPartyAndCSRF`.
- Row "OIDC/OAuth conformance": add e2e evidence (go-oidc RP verifies id_token via discovery/JWKS; discovery advertises code only). Two non-conformances found and pinned: no `WWW-Authenticate` on `invalid_client` after Basic auth; RP-initiated logout ignores `post_logout_redirect_uri` without `client_id`.
- Row "Token validation": add `exp:0` never expires (pinned, skipped), header key injection and alg spellings refused, array `aud` refused (pinned).
- Row "Session revocation": E2E ✅ for revoke-one, sign-out-others, logout, RP-initiated logout; Integration ✅ for admin suspend and JTI denylist TTL.
- Row "CORS": add E2E (HTTP level) registered/unregistered origin on token, userinfo, revoke. New finding: host-less origin accepted at registration (pinned, low).
- Row "At-rest encryption / log redaction": Integration ✅ client secrets (both auth methods), signing keys, log-stream scan of the login + OAuth flow, error bodies.
- Row "Escalation SQL": Integration ✅ `ActorPermissions` / `RolePermissions`.
- Owner-review list (not bugs): signing-key rotate/compromise/retire and registration-flow role attach/detach are not step-up gated; webhook-endpoint delete has no step-up.

**Lead note:** the four bugs above are fixed in 1616fa65 (exp=0, host-less origin, Basic WWW-Authenticate; end_session was already fixed by OAU-007). Their tests are un-skipped.
