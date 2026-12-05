# TOK-005: Federated (Mode B) bearer tokens are rejected on every protected route yet treated as a logged-in session by /oauth/authorize

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code). To confirm at runtime: configure an OIDC IdP with `allow_token_federation=true` and an allowed audience. `GET /api/v1/oauth/userinfo` with that IdP's ID token returns 401 `Invalid or expired token`. `GET /api/v1/oauth/authorize?client_id=<client in IdP's tenant>&…` with the same Bearer returns a consent challenge or a code. |
| Mode | Both |
| Component | `internal/platform/middleware/multi_issuer_middleware.go`, `jwt_middleware.go`, `optional_auth_middleware.go`, `user_middleware.go`; `internal/server/router.go` (`buildMultiIssuerMiddleware`) |
| Standard | RFC 6750 §2–3; RFC 8693 (the standard way to trade an external token); OIDC Core §2 (ID tokens are audience-bound to the client) |

## Summary
The owner wants maintainerd to "accept tokens generated via OAuth2 (including from external IdPs)". `MultiIssuerAuthMiddleware` runs globally on the public router. It validates a foreign IdP token and writes an `AuthContext` only. Every protected route then runs `JWTAuthMiddleware` first, which re-validates the raw header token against maintainerd's keys and returns 401. So the feature never works where it is meant to. The one place it does take effect is unintended: `OptionalUserContextMiddleware` (on `GET /oauth/authorize`) passes the request through untouched when its own validation fails. The federated `AuthContext` survives, and a foreign ID token is turned into maintainerd authorization codes with no login UI, no `sid` and no `acr`. The middleware also has latent panics, no negative cache, and no handler-level tests.

## Evidence
1. Mounted globally: `router.go:213-216` (`r.Use(multiIssuerMW)`).
2. The federated branch sets only `AuthContext` (`multi_issuer_middleware.go:133-175`):
   ```go
   auth, err := loadUserContext(r.Context(), principal.UserID, principal.TenantID)
   ...
   r = WithAuthContext(r, auth)
   next.ServeHTTP(w, r)
   ```
3. Protected groups always start with `JWTAuthMiddleware` (for example `oauth/routes.go:83`, `user/routes.go:19`). It re-reads the header token and calls `jwt.ValidateAccessTokenWithContext` (`jwt_middleware.go:113-116`), so the foreign token gets 401. The pre-set-AuthContext shortcut in `UserContextMiddleware` (`user_middleware.go:69-75`) is therefore unreachable.
4. `optional_auth_middleware.go:55-68`: a foreign Bearer fails `ValidateAccessTokenWithContext`, then `next.ServeHTTP(w, r)` runs with the upstream `AuthContext` still attached. `handler_authorize.go:110-141` sees `auth.User`/`auth.Tenant` and calls `Authorize`. The code carries no session (`callerSessionUUID` is nil), and `RequiredACR`/`acr_values` checks see `claims == nil`.
5. The first-party branch uses the permissive validator: `multi_issuer_middleware.go:107` calls `ValidateTokenWithContext`, which accepts ID, refresh and step-up tokens, and stores their claims as `JWTClaims`. It is harmless today only because downstream middleware re-validates. Lines 124-131 repeat the same parse and check (dead code).
6. Nil-principal panic: `router.go:440-457`. `resolvePrincipal` returns `(nil, nil)` when `IDPRepo.FindByID` finds nothing (`database/base_repository.go:176-179` maps not-found to `nil, nil`) or when `FederationService` is not a `PrincipalResolver`. The middleware then dereferences `principal.UserID` (`multi_issuer_middleware.go:166`) and panics (500). This is reachable when an IdP is deleted inside the 5-minute per-process cache window (`:80`).
7. No negative cache: every Bearer with an unknown `iss` costs a `FindByIssuer` query, and a valid foreign token can JIT-provision a user. This happens on **any** public route, `/health` included, because `r.Use` precedes route registration.
8. Tests: only `isFirstPartyIssuer` is unit-tested (`multi_issuer_first_party_test.go`). No test drives `MultiIssuerAuthMiddleware` or `buildMultiIssuerMiddleware`.

## Impact / failure scenario
- A partner backend sends a Google ID token to `/api/v1/account` or `/oauth/userinfo` and gets 401. The advertised capability ("Multi-issuer acceptance — configured foreign OIDC id_tokens accepted by middleware", `plan/auth/README.md:182`) does not exist.
- A client that obtains a user's foreign ID token can call `/oauth/authorize` with it and get a maintainerd code for any client of that tenant that does not require consent. This bypasses maintainerd's login, MFA policy (unless `RequiredACR=2`), and the session binding that logout relies on.

## Root cause
Mode B was added as a pre-middleware that writes `AuthContext`. The protected-route contract, however, is "`JWTClaims` from `JWTAuthMiddleware`", and the optional middleware does not reset upstream state when its own validation fails.

## Recommended fix
1. **Preferred:** trade the external token at the token endpoint (RFC 8693, `subject_token_type=…:id_token`/`…:jwt`) for a maintainerd access token bound to a client, an audience and the tenant. The workload-federation front door already exists (`service_token_exchange.go`). Then remove the global middleware. This gives clean `aud`, tenant, session and revocation semantics and is how Auth0, Cognito and Keycloak do it.
2. If direct acceptance must stay: make `JWTAuthMiddleware` the single entry point. On a federated `iss`, resolve the principal and populate **`JWTClaims`** (Sub, TenantID, a configured federation `client_id`, `SubjectType: "federated"`, which is session-less) plus `AuthContext`. Never accept federated principals on OP-session endpoints (TOK-001).
3. Either way:
   - `OptionalUserContextMiddleware` must strip any upstream `AuthContext`/`JWTClaims` when it does not authenticate the request itself.
   - The first-party path must use `ValidateAccessTokenWithContext`.
   - Guard against a nil principal.
   - Add an `iss` negative cache.
   - Skip the middleware on routes that need no auth.

## Acceptance criteria
- [ ] A configured federated token either works end-to-end on a documented set of protected routes, or is rejected consistently everywhere including `/oauth/authorize`.
- [ ] `/oauth/authorize` never issues a code on the strength of a federated `AuthContext`.
- [ ] A deleted or disabled IdP gives 401, never 500.

## Tests to add
- `multi_issuer_middleware_test.go`: first-party access token passes; first-party ID token is rejected; unknown `iss` gives 401; inactive or federation-disabled IdP gives 401; audience mismatch gives 401; nil principal gives 401 (no panic); cache expiry.
- Router-level test: federated token on a JWT-protected route gives the documented behaviour; on `/oauth/authorize` it gives `login_required`.

## Related
TOK-001, TOK-006, TOK-013. See 05-iam-pdp-grpc-federation (federation/JIT).

## Fix 2026-11-28 (federation exchange tokens, gap left by OAU-001)
**Changed.** `generateTokens` (`internal/idp/service_federation.go`) is the only access-token mint for `/federation/token` (`ExchangeExternalToken`), `/federation/oauth2/callback` (`ExchangeOAuth2Code`) and the SAML ACS → `/federation/saml/exchange` result. It now stamps `oauth_issued: true` (`middleware.OAuthIssuedClaim`). These tokens are the calling app's credential, so `isHostedLoginSession` no longer accepts them at `/authorize`, consent, device or CIBA unless the app is first-party.

**Traced first: the identity SPA does not use these tokens as a session.**
- The SPA's own social login runs the broker: `/authorize?idp_hint` → `/oauth/token` (`web/identity/src/utils/oauthFlow.ts`, `OAuthCallbackPage.tsx`). Those tokens were already `oauth_issued` and first-party.
- Nothing in `web/identity` or `web/console` calls `/federation/token`, `/federation/oauth2/callback` or `/federation/saml/exchange`.
- A first-party client that did use them would still count as a session through the first-party resolver.

**Test** (fails without the fix): `TestFederationService_GenerateTokens_MarksAccessTokenOAuthIssued`.

**Still open (this ticket's original Mode B scope, in `internal/platform/middleware` / `internal/server`).**
- `OptionalUserContextMiddleware` still passes an upstream `AuthContext` through when its own validation fails, so a foreign ID token can still drive `/authorize` (Evidence 4).
- Other open items: the nil-principal panic, the `iss` negative cache, and the permissive first-party validator in `MultiIssuerAuthMiddleware`.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (the Mode B middleware items, branch `worktree-agent-a0cc963cf0d85887d`, commit `cce92509`).**
- `OptionalUserContextMiddleware` first drops any `AuthContext`/`JWTClaims` an earlier layer attached, so `MultiIssuerAuthMiddleware`'s federated principal for a foreign ID token can no longer drive `/authorize`.
- `MultiIssuerAuthMiddleware` validates first-party tokens with `ValidateAccessTokenWithContext` (an ID token is not a bearer), refuses a nil principal, and caches unknown or disabled issuers for the TTL (bounded at 1024 entries, since `iss` is caller-chosen; lookup errors are not cached).
**Tests** (fail without the fix): `TestOptionalUserContextMiddleware_DropsUpstreamPrincipal`, `TestMultiIssuerAuthMiddleware_NegativeCacheAndNilPrincipal` (unknown issuer cached, first-party ID token refused, nil principal refused).
**Not done.** The preferred long-term design (RFC 8693 exchange instead of direct acceptance) and skipping the middleware on routes that need no auth.
