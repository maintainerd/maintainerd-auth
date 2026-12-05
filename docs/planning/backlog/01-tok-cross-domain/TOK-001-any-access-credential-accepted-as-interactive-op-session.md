# TOK-001: Any access token, for any client or audience, is accepted as an interactive login session by /oauth/authorize and the consent, device and CIBA approval endpoints

> 🔁 **Duplicate of [OAU-001](../02-oauth-oidc-flows/OAU-001-any-client-access-token-accepted-as-interactive-session.md)** (lead review 2026-10-15). Fix and track on OAU-001; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [OAU-001](../02-oauth-oidc-flows/OAU-001-any-client-access-token-accepted-as-interactive-session.md) |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code). The full exploit was not run. To confirm at runtime: take an access token minted for a third-party client (scope `openid profile`) for an admin user. Call `GET /api/v1/oauth/authorize?client_id=<tenant console client>&response_type=code&redirect_uri=<its registered URI>&code_challenge=…` with `Authorization: Bearer <token>`, then redeem the returned code at `/oauth/token` with your own `code_verifier`. |
| Mode | Both |
| Component | `internal/platform/middleware/optional_auth_middleware.go`, `jwt_middleware.go`; `internal/oauth/routes.go`, `handler_authorize.go`, `service_authorize.go`, `handler_device.go`, `handler_ciba.go`; `internal/setup/seeder/006_client.go` |
| Standard | RFC 6749 §3.1 (the AS must authenticate the resource owner at the authorization endpoint), RFC 9700 §2.3 (privilege restriction), RFC 9068 §4 (resource servers must validate `aud`), OWASP ASVS V3 (session management) |

## Summary
The OP has no login session of its own. `GET /oauth/authorize`, `POST /oauth/consent`, `POST /oauth/authorize/continue`, `POST /oauth/device` and `POST /oauth/ciba/approve` treat **any** valid access token as proof that the user is interactively logged in. The token can arrive as a Bearer header or a cookie. Nothing checks which client it was minted for, its `aud`, or its scope. So a third-party app holding a narrow user token can drive `/authorize` server-to-server, approve consent itself, and read authorization codes from the JSON response. It can do this for any active client in the user's tenant, including the seeded public **console** and **identity** clients, and then redeem those codes with its own PKCE verifier. Signing in to one third-party app is therefore enough to get admin-console or account-management tokens for the user.

## Evidence
1. The session-aware and session-required groups accept any access token. `internal/oauth/routes.go:73-106`:
   ```go
   r.Use(middleware.OptionalUserContextMiddleware(userService, appCache))   // L74  → GET /authorize
   ...
   r.Use(middleware.JWTAuthMiddleware)                                      // L83
   r.Use(middleware.UserContextMiddleware(userService, appCache))           // L84
   r.Get("/consent/{challenge_id}", ...); r.Post("/consent", ...)           // L87-88
   r.Post("/authorize/continue", ...)                                       // L89
   r.Post("/device", ...); r.Post("/ciba/approve", ...)                     // L96, L100
   ```
2. `optional_auth_middleware.go:55-101` takes a Bearer **or** cookie token and checks only signature and `token_type`. It then resolves the user from the token's **own** `client_id` (`FindBySubAndClientID(ctx, claims.Sub, claims.ClientID)`, L85) and sets the AuthContext. There is no check on audience or client. `jwt_middleware.go:113` does the same for the other group.
3. `handler_authorize.go:110-156`: once `auth.User` is set, `Authorize` runs. A successful result is written to the **JSON body** (`resp.Success(w, OAuthAuthorizeResponseDTO{RedirectURI: result.RedirectURI})`, L154-156), and that redirect URI carries `code=`. The caller never has to control the redirect URI.
4. Tenant binding does not stop this. `service_authorize.go:267-275`: if the request host is unrecognized (for example a direct call to the API host), the client only has to be in the **session's** tenant. `resolveAuthorizeClient` (L550-580) explicitly allows the two seeded surface clients (`isSeededSurfaceClient`).
5. The seeded console and identity clients are public PKCE clients with no consent. `setup/seeder/006_client.go:79-83, 104-108`: `IsSystem: true`, `TokenEndpointAuthMethod: none`, `RequireConsent: false`. That means `needsConsent` returns false (`service_authorize.go:817-819`) and a code is issued immediately.
6. Consent for any other client is self-approvable. `HandleConsent` checks only `challenge.UserID != userID` (`service_authorize.go:653-656`).
7. Redemption needs only the verifier the attacker chose (`service_token.go:243-256`, **in-flight file**). The resulting console token has `client_id == aud == console`, so it passes `RequireManagementClient` (`management_client_middleware.go:64-66`). An identity-client token passes `RequireFirstPartyClient` (`first_party_middleware.go:80-82`).
8. Device and CIBA approval rely only on `AuthFromRequest` (`handler_device.go:49-77`, `handler_ciba.go:76-100`). Client X can start a device or CIBA request with broad scopes and approve it with the user's narrow token.
9. No test covers this. No test asserts that `/authorize`, `/consent`, `/device` or `/ciba/approve` refuse a token minted for a non-hosted-login client.

## Impact / failure scenario
- An admin signs in to third-party app X with `openid profile` (tenant policy `RequiredACR=2` is no barrier: X refreshes its own token to keep `acr`/`iat` fresh).
- X calls `GET /api/v1/oauth/authorize?client_id=<console>&redirect_uri=<console callback>&code_challenge=S256(v)&response_type=code&scope=openid` with `Authorization: Bearer <admin token for X>`.
- The response is `{"data":{"redirect_uri":"https://console…/callback?code=…"}}`.
- X calls `POST /oauth/token` with `grant_type=authorization_code&client_id=<console>&code=…&code_verifier=v`. It receives a console access token for the admin, which gives full use of the management API at the admin's permission level.
- With `client_id=<identity client>` instead, X gets a first-party token. That token can change email and password, strip MFA, export PII and erase the account (`router.go:273-295`).
- The in-flight change to `generateTokens` (adding a `permissions` claim per audience) would also put API permissions into these tokens.

## Root cause
An OAuth access token, which is a credential meant for resource servers, is reused as the OP's SSO session. None of the OP's interactive endpoints restrict the session credential to the hosted login client. maintainerd's own public-plane APIs also never check `aud`.

## Recommended fix
1. Add a `RequireHostedLoginSession` guard in `internal/platform/middleware`, modelled on `RequireFirstPartyClient`. It should accept a token only if `client_id == aud ==` the tenant's seeded **identity** client (resolver: `isSeededSurfaceClient` with name `SystemClientNameAuthIdentity`). Mount it on the `/authorize/continue`, `/consent*`, `/broker/resume`, `/device*` and `/ciba/approve|deny` group.
2. In `OptionalUserContextMiddleware`, treat any other token as anonymous, so `/authorize` falls through to `login_required`.
3. Keep Bearer allowed for the identity client, because the identity SPA retries step-up-gated calls with a Bearer elevated token (`web/identity/src/services/api/client.ts:212`). Cookie transport stays preferred.
4. For top-level navigations, deliver the code by `302` to `redirect_uri` instead of in JSON (see TOK-002). That removes the "read the code from the body" primitive.
5. Longer term, use a dedicated opaque OP session cookie (Keycloak `KEYCLOAK_IDENTITY` / Auth0 session model) separate from API access tokens.

Trade-off: any automation that drives `/authorize` with a non-identity token stops working. That is the intended outcome; such flows should use client_credentials or token exchange.

## Acceptance criteria
- [ ] `/oauth/authorize` with a token whose `client_id` is not the tenant's identity client behaves as unauthenticated (`login_required` / `PrepareAuthorize`).
- [ ] `/oauth/consent`, `/authorize/continue`, `/device`, `/device/deny`, `/ciba/approve`, `/ciba/deny` and `/broker/resume` return 403 for such tokens, whether sent as Bearer or cookie.
- [ ] The identity SPA cookie session and its Bearer step-up retry still work.
- [ ] A token minted for client X can never yield a code for client Y.

## Tests to add
- Middleware table test: identity-client token allowed; console token, third-party token and API-audience token rejected; both transports.
- `handler_authorize_test`: a third-party Bearer token on `/authorize` for the console client gives `login_required` and creates no code row.
- `handler_consent` / `device` / `ciba` tests: a third-party token gives 403.
- Regression: the end-to-end code-for-console scenario fails at `/authorize`.

## Related
TOK-002 (codes delivered in JSON), TOK-005 (federated token also treated as a session), TOK-009 (first-party model). See 02-oauth (consent), 03-authn (session model).

## Fix 2026-11-28
Fixed together with [OAU-001](../02-oauth-oidc-flows/OAU-001-any-client-access-token-accepted-as-interactive-session.md#fix-2026-11-28), where the change and its tests are described. Tokens issued by the OAuth token endpoints now carry `oauth_issued`. `/authorize`, consent, device and CIBA approval accept only a hosted-login session: `aud == client_id`, and the token is either not OAuth-issued or issued to a first-party client.
