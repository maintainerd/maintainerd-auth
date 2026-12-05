# OAU-001: Any client's access token is accepted as the user's interactive login session at /authorize, /consent, device and CIBA approval

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code) — end-to-end runtime repro recommended (see Tests to add) |
| Mode | Both |
| Component | `internal/oauth/routes.go`, `internal/oauth/handler_authorize.go`, `internal/oauth/service_authorize.go`, `internal/platform/middleware/optional_auth_middleware.go`, seeded surface clients (`internal/setup/seeder/006_client.go`) |
| Standard | RFC 6749 §10.2/§10.12, OIDC Core §3.1.2.3–3.1.2.4 (authorization/consent obtained from the End-User), RFC 9700 §4.1 |

## Summary
The endpoints that mean "the user is present in the hosted login UI" — `GET /oauth/authorize`, `POST /oauth/consent`, `POST /oauth/authorize/continue`, `POST /oauth/device`, `POST /oauth/ciba/approve`, and the consent-grant list/revoke routes — accept **any** valid user access token in an `Authorization: Bearer` header, including tokens minted for third-party OAuth clients. Because `/oauth/authorize` returns the authorization code in a JSON body, a third-party app (or any resource server that receives user tokens) can, without the user, approve its own consent screen, mint codes for other clients, and redeem a code for the tenant's public first-party console/identity client — obtaining a first-party token that passes `RequireFirstPartyClient` and can manage the account.

## Evidence
`internal/oauth/routes.go:73-77` — authorize is "session-aware" via the optional user middleware:
```go
r.Use(middleware.OptionalUserContextMiddleware(userService, appCache))
...
r.Get("/authorize", authorizeHandler.Authorize)
```
`internal/oauth/routes.go:82-101` — consent, continue, broker resume, device approve, CIBA approve and grants sit behind `JWTAuthMiddleware` + `UserContextMiddleware` only (no client / first-party check).

`internal/platform/middleware/optional_auth_middleware.go:26-35,64,85` — a Bearer header is accepted, any access token validates, and the user is resolved under the token's own `client_id`:
```go
case "bearer", "dpop":
    return parts[1], strings.ToLower(parts[0])
...
rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
...
loaded, lerr := userProvider.FindBySubAndClientID(ctx, claims.Sub, claims.ClientID)
```
`internal/oauth/handler_authorize.go:110-156` — with `auth.User` set, `Authorize` runs and the code-bearing redirect is returned **as JSON to whoever called**:
```go
result, oerr := h.authorizeService.Authorize(r.Context(), req, auth.User.UserID, auth.Tenant.TenantID)
...
resp.Success(w, OAuthAuthorizeResponseDTO{ RedirectURI: result.RedirectURI }, "Authorization successful")
```
`internal/oauth/service_authorize.go:267-275` — for a direct server-side call to the API host (Host is not a frontend host) tenant binding falls back to the token's own tenant, which the attacker's token satisfies. `:578-580` — the seeded console/identity system clients are explicitly allowed as public `client_id`s.

`internal/oauth/service_authorize.go:631-660` — `HandleConsent` only checks `challenge.UserID != userID`; it never checks that the caller is the hosted login app.

`internal/setup/seeder/006_client.go:66-83,91-108` (seeded for every tenant via `seed_tenant.go:51`) — console and identity clients are `ClientTypeSPA`, `TokenAuthMethodNone`, `RequireConsent=false`, grants `authorization_code`+`refresh_token`. `internal/oauth/authentication.go:43-48` accepts `none` for public clients, so the code is redeemable with only the PKCE verifier the attacker chose.

The existing guard for the self-service API (`internal/platform/middleware/first_party_middleware.go:36-91`, mounted at `internal/server/router.go:275`) is not applied to any `/oauth/*` route. `git log -S` shows the optional middleware on `/authorize` dates from `66f543da` (broker feature) with no later restriction.

## Impact / failure scenario
Preconditions: attacker controls any OAuth client M registered in tenant T that users sign into, and holds one user U's access token (normal for any RP; also true for any API that receives U's tokens).
1. **Consent bypass / scope escalation**: server-side `GET /api/v1/oauth/authorize?client_id=M&scope=openid offline_access <api scopes>&redirect_uri=<M's>&code_challenge=…` with `Authorization: Bearer <U's M token>` → JSON `consent_challenge`; then `POST /api/v1/oauth/consent {"challenge_id":…,"approved":true}` with the same bearer → JSON redirect with a code → M gets an offline refresh token for scopes U never approved.
2. **Cross-client code minting → account takeover**: same request with `client_id=<T's identity or console surface client>`, that client's public `redirect_uri`, and an attacker `code_challenge` → JSON redirect with a code (no consent for first-party) → `POST /oauth/token grant_type=authorization_code&client_id=<surface>&code_verifier=…` → first-party token for U bound to U's live session → passes `RequireFirstPartyClient` → change U's email/password/MFA, export PII; if U is a tenant admin, console-level authority.
3. Same pattern lets M approve pending device/CIBA requests as U and enumerate/revoke U's other app grants (`/oauth/consent/grants`).

## Root cause
"Holds a valid access token for U" is treated as "U is interacting with the hosted login UI". The hosted-login session and OAuth-issued API tokens are the same artifact (an access-token JWT in a cookie or Bearer header) and the interaction endpoints do not restrict which client or transport the session token came from. Returning codes in JSON (instead of a browser redirect) makes the code directly readable by a non-browser caller.

## Recommended fix
- Add a hosted-login session check for interaction endpoints: accept only a **cookie-borne** token whose `client_id` and `aud` equal the tenant's **identity surface client** (seeded `SystemClientNameAuthIdentity`); reject Bearer/DPoP headers and every other client's token. Implement e.g. `middleware.RequireHostedLoginSession` (reusing `ValidateAccessTokenWithContext`, DPoP binding, session + user-status checks) and mount it on `/authorize`, `/authorize/continue`, `/consent*`, `/broker/resume`, `/device*`, `/ciba/approve|deny`.
- Longer term (Keycloak/Ory model): a separate opaque IdP session cookie distinct from API access tokens; interaction endpoints accept only that.
- Defense in depth: require `Sec-Fetch-Site: same-origin` (or a CSRF header) on the JSON interaction API, and, with OAU-002, deliver codes by 302 browser redirect so they are not returned to arbitrary XHR callers.
- Rejected alternative: mounting `RequireFirstPartyClient` — insufficient, because console tokens are also "first-party" and must not drive `/authorize` for other clients either.

## Acceptance criteria
- [ ] `GET /oauth/authorize` with `Authorization: Bearer <token for any client>` and no hosted-login cookie returns `login_required` (never a code or consent challenge).
- [ ] `/oauth/consent`, `/authorize/continue`, `/broker/resume`, `/device`, `/device/deny`, `/ciba/approve`, `/ciba/deny`, `/consent/grants*` reject tokens not issued to the identity surface client via cookie.
- [ ] A token for client M cannot obtain a code for client N under any combination of Host / Origin / X-Forwarded-Host headers.
- [ ] Existing hosted-login flows (password, magic link, broker, signup continue, consent page) still work.

## Tests to add
- Router-level test: third-party token as Bearer → `/authorize` for (a) the same client with new scopes, (b) the seeded console client → expect `login_required`.
- `/oauth/consent` with a third-party bearer for a challenge belonging to that user → 401/403.
- Device verify / CIBA approve with a third-party bearer → rejected.
- Regression: identity-surface cookie session still yields code / consent challenge.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-001](../01-tok-cross-domain/TOK-001-any-access-credential-accepted-as-interactive-op-session.md)
OAU-002 (codes delivered as JSON by design), OAU-005 (optional middleware skips session/status checks), OAU-006 (broker path skips consent). Area 01 (JWT/middleware chain: no audience restriction in `ValidateAccessTokenWithContext`), area 03 (hosted-login session model).

## Re-audit 2026-11-28
One more way a third-party token becomes the user's IdP session: cookie token delivery. `deliverAuthCookies` (`internal/oauth/cookie_delivery.go`, wrapped around the default grants at `internal/oauth/routes.go:124-128`) stores the token response as the IdP-host auth cookies whenever the request carries `X-Token-Delivery: cookie` — no client check. A third-party client whose origin passes CORS can make the browser's `access_token` cookie on the IdP host be ITS token, which `JWTAuthMiddleware`/`OptionalUserContextMiddleware` then accept as the interactive session. Fix direction is the same first-party gate; ECO-014 already recommends restricting cookie mode to first-party clients — keep the console's cookie delivery working. Cross-origin reach depends on the CORS config (Likely, not run).

## Fix 2026-11-28
Also closes [TOK-001](../01-tok-cross-domain/TOK-001-any-access-credential-accepted-as-interactive-op-session.md).

**Why not the recommended "identity client only" rule.** The hosted login page signs the user in under the *calling app's* `client_id`. `web/identity` `resolvePublicAuthContext` sends the external `client_id` to `/login`, and authn mints the session cookie with `client_id == aud == <external app>`. `OAuthAuthorizePage` then calls `GET /oauth/authorize` with that cookie. If only identity-client tokens counted as a session, every external-host app would get `login_required` forever. Cookie-only transport does not separate the two cases either: a server-side caller can set any `Cookie` header.

**What changed.** Whether a token is a session is now decided from the signed token, not from how it was sent:
- `internal/oauth/service_security_policy.go`: `oauthAccessTokenOptions` is the base for every OAuth-endpoint access token (code, refresh, client_credentials, device, CIBA, token exchange). It now stamps `oauth_issued: true`.
- `internal/platform/middleware/hosted_login_session.go`: `isHostedLoginSession` requires `aud == client_id`, so API-audience tokens are rejected. If the token is `oauth_issued`, its client must also be first-party by domain (`IsFirstPartyClient`, the same resolver `RequireFirstPartyClient` uses). `RequireHostedLoginSession` returns 403 otherwise.
- `OptionalUserContextMiddleware` treats a non-session token as no session, so `/authorize` answers `login_required`.
- `internal/oauth/routes.go`: consent (get/post), `/authorize/continue`, `/broker/resume`, `/consent/grants*`, `/device`, `/device/deny`, `/ciba/approve` and `/ciba/deny` now sit behind `RequireHostedLoginSession`. `/userinfo` and `/end_session` stay open to any client token.
- `internal/server/router.go`: passes `application.ClientService` as the resolver (one line).

**Re-audit (cookie delivery).** Session status no longer depends on where the cookie came from. A third-party token put in the IdP cookie through `X-Token-Delivery: cookie` is `oauth_issued` and not first-party, so it is not a session. Restricting cookie delivery itself (the cookie clobber) is left to ECO-014.

**Behaviour kept.** All of these still count as a session:
- the hosted login for external apps (password, MFA, magic link, SMS, federation, signup continue, consent page);
- the identity SPA's own broker login (an `oauth_issued` identity-client token, first-party);
- the console's cookie session (first-party);
- the step-up Bearer retry.

No SPA change was needed.

**Tests** (each fails without the fix, shown with `go test -overlay`):
- `internal/oauth`: `TestOAuthPublicRoute_ClientTokenIsNotAnInteractiveSession`. It fails both with the guard disabled and with the marker removed.
- `internal/platform/middleware`: `TestRequireHostedLoginSession`, new cases in `TestOptionalUserContextMiddleware`, and `TestBuildJWTClaims_OAuthIssued`.

**Left open**
- OAuth access tokens issued before deploy carry no marker. They still count as a session until they expire, which is one access-token TTL.
- The marker is a deny-list: a new OAuth mint path must start from `oauthAccessTokenOptions`.
- TOK-005: federation `ExchangeExternalToken` gives a calling app an unmarked token. That token still counts as a session.

**Lead review 2026-11-28:** still open: tokens from the federation exchange (`idp/service_federation.go`, TOK-005) do not carry `oauth_issued`, so they still count as a session. Close it with the IDP-006 / TOK-005 fix.

## Fix 2026-11-28 (federation exchange gap, from the lead review)
Federation exchange tokens now carry `oauth_issued`. `generateTokens` in `internal/idp/service_federation.go` mints the access token for `/federation/token`, `/federation/oauth2/callback` and `/federation/saml/exchange`, and so they are no longer a hosted-login session for a third-party app.
- The identity SPA's social login does not use these endpoints: it uses the broker → `/oauth/token`, which is already marked and first-party. No SPA change.
- Test: `TestFederationService_GenerateTokens_MarksAccessTokenOAuthIssued` (fails without the fix).
- TOK-005 has the details. Its Mode B middleware items (a foreign ID token's upstream `AuthContext` surviving into `/authorize`) are tracked there.

