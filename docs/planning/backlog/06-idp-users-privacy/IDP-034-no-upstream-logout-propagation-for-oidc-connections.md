# IDP-034: Upstream OIDC logout never reaches maintainerd — `idp_session_id` is recorded but never read, and the existing back-channel receiver cannot accept upstream logout tokens

> 🔁 **Duplicate of [TOK-015](../01-tok-cross-domain/TOK-015-backchannel-logout-receiver-accepts-only-own-signed-logout-jwts.md)** (lead review 2026-10-15). Fix and track on TOK-015; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-015](../01-tok-cross-domain/TOK-015-backchannel-logout-receiver-accepts-only-own-signed-logout-jwts.md) |
| Type | Design change |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`ResolveBrokerUser`), `internal/authn/service_session.go`, `internal/oauth/service_session.go` (receiver), `internal/oauth/routes.go` |
| Standard | OpenID Connect Back-Channel Logout 1.0 (RP role), Front-Channel Logout 1.0 |

## Summary
For brokered OIDC logins the upstream `sid` is stored in `user_sessions.idp_session_id`, with a comment that this "is how an upstream provider's back-channel logout locates the session". Nothing reads it. A back-channel logout receiver exists in `internal/oauth` (`service_session.go` `BackchannelLogout`), but per TOK-015 it validates logout tokens only against maintainerd's own keys, has no per-IdP discriminator and never consults `idp_session_id`, so a `logout_token` from Entra/Okta/Auth0/Keycloak can never be honoured. When a user signs out of (or is disabled at) the upstream IdP, maintainerd sessions and refresh credentials minted from that login stay valid until they expire. SAML has IdP-initiated SLO; OIDC connections have no equivalent.

## Evidence
`internal/idp/service_federation.go:1311-1321`
```go
// Record the upstream session: idp_session_id is how an upstream provider's
// back-channel logout locates the session. ...
if upstreamSID, _ := claims["sid"].(string); strings.TrimSpace(upstreamSID) != "" {
	brokerAttrs.IDPSessionID = &upstreamSID
}
```
Repository-wide `grep` for `idp_session_id` / `IDPSessionID` finds only the migration (047), the model, the session-creation path and this writer — no reader. The receiver's validation path is documented in TOK-015 (`internal/oauth/service_session.go:25, 47-55, 234`), which this audit did not re-trace.

## Impact / failure scenario
Enterprise customers expect "disable in Entra/Okta ⇒ signed out everywhere"; today the maintainerd session survives upstream logout/termination (bounded by session/refresh lifetimes). Combined with IDP-007-style misuse, there is no upstream kill switch.

## Root cause
Session schema anticipated back-channel logout from upstream OPs, but the receiver was built for maintainerd-signed tokens only and never wired to `idp_session_id`.

## Recommended fix
Give the receiver a per-provider route (e.g. `POST /federation/oidc/backchannel-logout/{provider_identifier}`) and, for upstream tokens: validate the `logout_token` (JWKS of that provider, `iss`, `aud` = provider client id, `events` claim, `jti` replay cache, no `nonce`), then revoke sessions matching `idp_session_id = sid` (or all sessions of the identity for `sub`), and refresh credentials bound to them. Publish the URI for admins to register at the upstream. Optionally support front-channel logout.

## Acceptance criteria
- [ ] A valid upstream `logout_token` revokes the matching maintainerd sessions and their refresh credentials.
- [ ] Replayed or wrongly-signed logout tokens are rejected.

## Tests to add
- Handler/service tests: valid logout token → sessions revoked; bad signature / wrong `aud` / replay → 400.

## Related
- 🔁 Duplicate of TOK-015 (area 01) — the back-channel logout receiver cannot accept upstream logout tokens; this ticket adds that `user_sessions.idp_session_id` is written but never read.
- Area 03 (sessions/logout).
- IDP-006 (status not enforced at federated login).
