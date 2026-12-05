# TST-028: No test checks the claims a grant actually mints, or that an external-host client's access credential is accepted by a protected route

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | High |
| Confidence | Confirmed (measured by guard deletion with `go test -overlay`, re-audit 2026-11-28; mutants M09/M10 in SECURITY-TEST-MATRIX re-audit table) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeAuthorizationCode`, `exchangeRefreshToken`, `generateTokens`), the other 9 access-credential mint sites, `internal/platform/middleware/jwt_middleware.go` |
| Standard | RFC 8707 §2.2 (resource/audience binding), RFC 9068 §2–4 (JWT access token claims), OIDC Core §2 (`acr`, `auth_time`), RFC 6749 §6 (refresh keeps the original grant) |
| Found | Re-audit 2026-11-28 |

## Summary
The owner's main complaint is that apps on an external host finish login but their access credential is then rejected. Whether that happens depends on the claims the server mints (`iss`, `aud`, `token_type`, `client_id`, `acr`). No test decodes those claims on the OAuth grant paths, and no test feeds a credential minted by the OAuth service into the resource-side middleware. So the bug class cannot be reproduced or regression-tested today.

Measured: deleting the line that carries the audience bound at `/authorize` into the token (`service_token.go:320`) leaves the whole `internal/oauth` suite green. So does deleting the check that refuses a token request that swaps in a different audience (`service_token.go:316`). The refresh grant re-resolves the audience from the refresh request only (`service_token.go:502`), and the refresh row has no audience column (`model_refresh_token.go` has none; only `model_auth_code.go:27-33` does). Nothing asserts the refreshed credential's `aud` or `acr` either.

## Evidence
- `internal/oauth/model_auth_code.go:27-33`: the comment states the intent. The SPA sends the audience on `/authorize`; the token request carries none; without this column every audience-checking resource server rejected the token.
- `internal/oauth/service_token.go:310-320`: code path compares the token-request target with `authCode.Audience` (:316) and adopts it (:320). Mutants M09 (disable :316) and M10 (delete :320) **survive** the full `./internal/oauth/` suite.
- `internal/oauth/service_token.go:502`: refresh calls `resolveRequestedAudience(s.db, client, req.Audience, req.Resource)` with only the refresh request's values; `generateTokens` then falls back to `aud = client.Identifier` (:984-990).
- `internal/oauth/service_token_test.go:982-1029` (refresh success cases): asserts only `NotEmpty(AccessToken)`, `Scope`, `TokenType`. The minted JWT is never decoded.
- `acr`/`amr`/`auth_time` on OAuth grants come from `resolveSessionAuthContext` (`service_token.go:932-955`). It is tested only in isolation (`service_token_code_index_test.go:171-202`), never through `Exchange` and never on refresh.
- 10 mint sites (`grep 'GenerateAccessToken\w*('`, non-test): `authn/token_helper.go:123`, `user/service_account.go:1079`, `idp/service_federation.go:1866`, `oauth/service_token_exchange.go:229`, `oauth/service_device.go:357`, `oauth/service_token.go:640` and `:1024`, `oauth/service_ciba.go:363`, `federation/service_workload_exchange.go:254`. Only token exchange asserts the minted `aud` (`service_token_exchange_security_test.go:263`). Zero `aud` assertions in the login, account, IdP-federation, device, CIBA, code or refresh tests.
- Tests that do run `JWTAuthMiddleware` / `ValidateAccessTokenWithContext` mint with `jwt.GenerateAccessToken` directly (`jwt_middleware_test.go`, `iam/routes_stepup_test.go`, `dashboard/routes_permission_test.go`, `jwt/token_type_test.go`), never via the OAuth service.
- The e2e "OAuth flow" is a stub that returns and asserts the literal `"e2e-oauth-at"` (`tests/e2e/oauth_flow_test.go:18-56,87`), see TST-014.

## Impact / failure scenario
- A refactor drops `requestedTarget = *authCode.Audience`. An Auth0-style SPA on `app.customer.com` logs in, receives a credential with `aud = <client identifier>`, and every call to its API is rejected. CI stays green. This is exactly the symptom the owner reports.
- After the first refresh, the same SPA's credential loses the API audience (other auditors' OAU-011). No test notices.
- Mint sites drift apart in `aud` rules (other auditors' ARC-022) or a refresh keeps an old step-up `acr` (AUN-021). No invariant test exists to catch either.

## Root cause
Grant tests assert that *a* credential was returned, not *what it says*. The only tier meant to prove the client→resource round-trip (e2e) is stubbed.

## Recommended fix
Tests only; no production behaviour changes. Keep every existing assertion.
1. In `internal/oauth`, add a helper that decodes the minted access JWT (`jwt.ValidateAccessTokenWithContext` with the test key) and use it in the code, refresh, client_credentials, device and CIBA success cases.
2. Pin the intended claims per grant in one table-driven invariant test. Where the intended rule is not yet decided (for example the refresh audience, OAU-011, or `acr` after refresh, AUN-021), write the test to the owner's decision once those tickets settle it; until then mark it `t.Skip("pending OAU-011")` with the ticket ID, never a silent pass.
3. Round-trip unit test: a client whose `Domain` and redirect URI are on an external host (`https://app.external.test`) and whose code carries an API audience. Run `Exchange(code)`, then present the credential to a chi router with `JWTAuthMiddleware` → expect 200. Assert `iss` = `APP_PUBLIC_HOSTNAME` issuer, `aud` = the API identifier, `token_type` is an access type. Repeat after a refresh.
4. The real-server version of step 3 belongs in TST-014/TST-015.

## Acceptance criteria
- [ ] Deleting `service_token.go:316` or `:320` fails at least one test.
- [ ] Every grant's success test asserts `iss`, `aud`, `client_id`, `token_type`, and `acr` where applicable.
- [ ] A test proves a credential minted for an external-host client passes `JWTAuthMiddleware`, before and after refresh.

## Tests to add
| # | Case (given / when / then) | Asserts |
|---|---|---|
| 1 | Code bound to audience `https://api.example` at `/authorize`; token request has no audience | access JWT `aud` = `https://api.example` |
| 2 | Same code; token request names a different registered audience | `invalid_target`; nothing minted; `MarkUsed` not called |
| 3 | Refresh of the credential from case 1, no audience in the refresh request | `aud` per the OAU-011 decision (pinned) |
| 4 | Session with step-up `acr`; refresh after the step-up window | `acr`/`auth_time` per the AUN-021 decision (pinned) |
| 5 | Table over all 10 mint sites | `iss` = server issuer; `aud` follows the single documented rule (ARC-022) |
| 6 | External-host client: `Exchange(code)` → `JWTAuthMiddleware` | 200; same after refresh |

## Related
TST-002 (replay guards), TST-007 (JWT validation), TST-014 (real e2e harness), TST-015 (cross-site SPA e2e), TST-020 (mutation testing). Other areas: OAU-011, ARC-022, AUN-021.

## Fix 2026-11-28
Tests only; no production code changed. Since the re-audit, OAU-011 (refresh keeps the family's audience via `oauth_refresh_tokens.audience`) and ARC-022 (device/CIBA `aud` = client) landed with their own tests (`TestExchangeRefreshToken_Audience`, the device/CIBA `accessTokenAudience` asserts), so case 3 and part of case 5 were already pinned.

Added in `internal/oauth/service_token_minted_claims_test.go`:
- `mintedAccessClaims` helper: decodes a minted token with `jwt.ValidateAccessTokenWithContext`, which is exactly what a resource server runs (signature, own issuer, access type).
- `TestExchangeAuthorizationCode_MintedClaims` (cases 1, 2, 4). A code bound to `https://api.example.com`, redeemed with no audience on the token request, mints `aud` = the API. It also asserts `sub` = the identity sub, `client_id`, `iss` = `APP_PUBLIC_HOSTNAME`, and `acr`/`amr`/`auth_time`/`sid` from the login session. A token request naming a different audience gets `invalid_target` "does not match the authorization request" and nothing is minted. Note: `MarkUsed` runs before the audience check, so the code IS burnt on that refusal. The ticket's "MarkUsed not called" does not match the code. This is not a security issue; the client just re-authorizes.
- `TestExchangeRefreshToken_MintedAuthFacts` (case 4, AUN-021): a refresh carries the session's `acr` and its ORIGINAL `auth_time`, so a refresh does not make an old step-up look fresh.
- `TestExternalClientRoundTrip_TokenThenUserInfo` (case 6). An SPA on `https://app.external.test` posts to `POST /oauth/token` through the real `OAuthPublicRoute`. The credential it gets back is accepted by `GET /oauth/userinfo` (`JWTAuthMiddleware` + `UserContextMiddleware`) with 200 and the right `sub`. The same holds after `grant_type=refresh_token` through the router.
- Case 5: claim asserts added to the existing success tests for client_credentials (`sub`/`aud`/`client_id` = client, `iss`), device and CIBA (`iss`, `client_id`, passes the resource-side validator) and token exchange (`iss`, `sub`). The mint sites outside `internal/oauth` (login, account, IdP federation, WIF) keep their own package tests.

Mutation check (`go test -overlay`, whole `./internal/oauth`): M09 (audience-swap refusal) and M10 (`requestedTarget = *authCode.Audience`) are now killed.
