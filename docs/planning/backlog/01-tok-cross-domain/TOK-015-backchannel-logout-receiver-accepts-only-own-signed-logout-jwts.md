# TOK-015: The back-channel logout receiver only accepts logout tokens signed by this server and never checks `aud`, so upstream IdP logouts cannot work

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: configure an upstream OIDC IdP (Keycloak) with its back-channel logout URL pointing at `/api/v1/oauth/logout/backchannel`, then log out at Keycloak. Expect maintainerd to return 400 `logout_token is invalid or expired` and the maintainerd session to survive. |
| Mode | Both |
| Component | `internal/oauth/service_session.go:25, 46-78, 228-290`; `handler_session.go:68-91`; `routes.go:177-178`; `internal/platform/jwt/jwt.go:1238-1273` |
| Standard | OIDC Back-Channel Logout 1.0 §2.4 (logout token; explicit `typ: logout+jwt` recommended), §2.6 (validate `iss`/`aud`/`iat` against the OP that sent it; `sid`-only tokens are valid) |

## Summary
The receiver is meant to let an **upstream** OP end maintainerd's local session. It validates the incoming logout token with `jwt.ValidateTokenWithContext`, meaning maintainerd's **own** keys and issuer allowlist, so a logout token from Google, Okta, Keycloak or Entra can never validate. It also requires `sub` (the spec allows `sid`-only), never checks `aud`, and resolves the client from a `client_id` claim that upstream OPs do not send. The only tokens it can accept are ones maintainerd minted for its own RPs, so the endpoint does nothing useful. Logout tokens maintainerd emits also lack the recommended `typ: logout+jwt` header.

## Evidence
1. Own-key validation: `service_session.go:25` (`var oauthSessionValidateTokenWithContext = jwt.ValidateTokenWithContext`) used at `:234`.
2. Shape rules (`service_session.go:47-55`):
   ```go
   if sub == "" && sid == "" { … }
   // This server can only act on a token whose subject it can resolve.
   if sub == "" {
       return apperror.NewOAuthInvalidRequest("logout_token is missing the sub claim")
   }
   ```
3. There is no `aud` check anywhere in `validateLogoutTokenShape` or `BackchannelLogout`. The client comes from `claims["client_id"]` (`:252-256`), a claim §2.4 does not define.
4. A single endpoint with no IdP discriminator (`routes.go:177-178`), so the receiver cannot tell which upstream sent the token.
5. Emitter: `GenerateLogoutToken` signs with only `kid` in the header (`jwt.go:1270-1272`). Note that `validateTokenClaims` requires `sub` (`jwt.go:1155-1165`), so even a `sid`-only token maintainerd itself mints would fail its own validator.

## Impact / failure scenario
A user logs out at the corporate IdP (single logout). Their maintainerd session and every RP session derived from it stay alive until expiry. `plan/auth/README.md:138` lists "RP-side receiver" as shipped.

## Root cause
The receiver reuses the generic first-party token validator, which assumes every JWT it sees was signed by maintainerd.

## Recommended fix
1. Mount the receiver per upstream IdP: `POST /api/v1/oauth/logout/backchannel/{idp_identifier}`.
2. Validate with that IdP's JWKS, reusing the federation OIDC validator (`idpValidateOIDCToken`). Check `iss == idp.Issuer`, `aud ∋` the client_id maintainerd registered at that IdP, `iat` window, the `events` member, no `nonce`, and `jti` replay (the existing shared replay store).
3. Accept `sid`-only tokens. Map `(iss, sub)` → `user_identities`, or `(iss, sid)` → broker sessions, then `terminateSessions`.
4. Set `typ: logout+jwt` on emitted logout tokens.
5. Advertise `backchannel_logout_supported` only for the OP side (sender), and document receiver URLs per IdP.

## Acceptance criteria
- [ ] A logout token signed by a configured upstream IdP terminates the matching maintainerd session(s).
- [ ] A logout token with the wrong `aud`, or signed by maintainerd itself, is rejected.
- [ ] `sid`-only upstream tokens work.
- [ ] Emitted logout tokens carry `typ: logout+jwt`.

## Tests to add
- Service tests with a fake upstream JWKS: valid; wrong `aud`; wrong `iss`; replay; `sid`-only; maintainerd-signed (rejected).
- `jwt` test: logout token header `typ`.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-034](../06-idp-users-privacy/IDP-034-no-upstream-logout-propagation-for-oidc-connections.md)
TOK-008 (explicit typing). See 05-iam-pdp-grpc-federation (broker sessions), 03-authn-mfa-sessions (session termination).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 4 only, branch `worktree-agent-a0cc963cf0d85887d`, commit `e06ef530`).** Emitted logout tokens carry `typ: logout+jwt`.
**Left open.** The receiver itself: per-IdP mount (`/oauth/logout/backchannel/{idp}`), validation against that IdP's JWKS/issuer/`aud`, `sid`-only tokens mapped through `user_identities` or broker sessions, and rejecting maintainerd-signed tokens there.

## Fix 2026-11-28 (sweep 4)
- New receiver per provider: `POST /api/v1/federation/oidc/backchannel-logout/{provider_identifier}` (public plane, in OpenAPI). It verifies the `logout_token` with **that provider's** discovered JWKS, issuer and `aud` = its client id (`idpVerifyUpstreamJWT`, go-oidc, expiry not required), then Back-Channel Logout 1.0 §2.6: `iat` within 10 min, the logout event, no `nonce`, `sub` or `sid`, and a single-use `jti` (`SET NX`). A token signed by this server is therefore refused there.
- `sid` ends the sessions brokered from that upstream session (`user_sessions.idp_session_id`, recorded by the broker since the earlier fix); `sub` alone ends every session the user opened through that provider. Each goes through `SessionService.RevokeSession`, so their refresh tokens are revoked and this server's own RPs are notified (OAU-021).
- Answers 200, or 400 `{"error":"invalid_request"}` (500 `server_error` for internal failures); never a redirect.
- Tests: `TestFederationService_HandleOIDCBackchannelLogout` (sid path, replay, nonce/no event/stale iat/no sub-sid/no jti refused), `TestFederationHandler_OIDCBackchannelLogout`. New feature, so they cannot build on the old code.
- Note: sessions created by the federated MFA step (OAU-006) and by SAML/OAuth2-code token issuance do not record `identity_provider_id`/`idp_session_id`, so an upstream logout does not reach them. The old `/oauth/logout/backchannel` (this server's own tokens) is unchanged.
