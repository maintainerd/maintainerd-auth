# OAU-021: Back-channel logout is never delivered to relying parties, and the OP's own back-channel endpoint is a no-op

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_backchannel_logout.go`, `internal/oauth/service_session.go` (`BackchannelLogout`), `internal/oauth/routes.go`, client registration (`backchannel_logout_uri`) |
| Standard | OIDC Back-Channel Logout 1.0 §2.1–§2.7 |

## Summary
`BackchannelLogoutNotifier` (signs logout tokens and POSTs them to each client's `backchannel_logout_uri`) is implemented but never constructed or called — no logout path notifies RPs, even though clients can register `backchannel_logout_uri` and the plan marks "OP-side sender" as done. Separately, `POST /api/v1/oauth/logout/backchannel` validates incoming logout tokens against **this server's own signing key** and looks the user up by a `client_id` claim that logout tokens (including the ones this server's `GenerateLogoutToken` would mint) never carry, so it cannot act on any real logout token.

## Evidence
`internal/oauth/service_backchannel_logout.go:51` — `NewBackchannelLogoutNotifier` has no callers (`grep -rn "NewBackchannelLogoutNotifier\|\.Notify(" internal cmd` → only its own definition); introduced in `d1a8a9f5` without wiring.
Clients accept the URI: `internal/client/service_client.go:723,1210`. Plan claim: `plan/auth/README.md` "Backchannel logout — OP-side sender (signed logout tokens) + RP-side receiver".
`internal/oauth/service_session.go:234` validates with `oauthSessionValidateTokenWithContext` (= `jwt.ValidateTokenWithContext`, our key store); `:252-259`:
```go
clientID := ""
if aud, ok := claims["client_id"].(string); ok {
    clientID = aud
}
user, err := s.userRepo.FindBySubAndClientID(sub, clientID)
```
`internal/platform/jwt/jwt.go:1238-1272` (`GenerateLogoutToken`) sets `aud`, never `client_id`, so `FindBySubAndClientID(sub, "")` finds no user and nothing is revoked.

## Impact / failure scenario
User logs out of the hosted login / one RP → other RPs in the same browser session stay logged in indefinitely (their own sessions are never told). RPs that rely on back-channel logout for single logout (Spring `OidcBackChannelLogoutHandler`, NextAuth patterns) never receive a token. An integrator POSTing a logout token to `/oauth/logout/backchannel` gets `200` but nothing happens.

## Root cause
The sender was built but not integrated into session termination; the receiver endpoint's purpose (upstream IdP → us?) was never defined, so it validates against the wrong key set and the wrong claim.

## Recommended fix
- Track which clients received tokens in each session (`oauth_authorization_codes.user_session_uuid` / `oauth_refresh_tokens.user_session_uuid` already provide the client set per `sid`).
- Construct the notifier in the composition root and call `Notify(tenantID, sub-per-client, sid, clients)` from every session-termination path (authn logout, `end_session`, admin session revoke, user disable, consent revoke); use the per-client `sub` (`resolveUserSub`), and send `sid` only if `backchannel_logout_session_required`.
- Add retry with backoff (outbox) instead of fire-and-forget.
- Advertise `backchannel_logout_supported` / `backchannel_logout_session_supported` once wired.
- For the inbound endpoint: either remove it, or redefine it as "upstream IdP logout" and validate against the upstream provider's JWKS/issuer, resolving the user by the federated identity.

## Acceptance criteria
- [ ] Ending a browser session POSTs a valid logout token (`iss`, `aud`=client, `sub`, `sid`, `events`, `jti`, no `nonce`) to every RP with a registered URI that participated in that session.
- [ ] Discovery advertises the capability only when enabled.
- [ ] The inbound endpoint either is removed or terminates the correct federated session for a correctly signed upstream token.

## Tests to add
- Notifier invoked from logout paths with the right client set (mock notifier).
- Delivery test against `httptest` server asserting token claims.

## Related
OAU-007 (RP-initiated logout), OAU-020 (consent revoke), OAU-029 (client-assertion replay guard; the logout-token guard is already Redis-backed via SetLogoutTokenReplayStore). Area 03 (session termination paths).

## Re-audit 2026-11-28
Still unwired (grep for `NewBackchannelLogoutNotifier` / `.Notify(` finds only the definition). Front-channel logout is in the same state: clients can store `frontchannel_logout_uri` (`internal/client/types.go:88`, `internal/client/model_client.go:102`) but no code reads it, and discovery does not advertise `frontchannel_logout_supported`. Either wire it with the back-channel fix or hide/flag the field in the console so operators do not assume it works. Keep discovery's current honesty (neither feature advertised) until it is wired.

## Fix 2026-11-28
- The notifier (`service_backchannel_logout.go`) now has `SessionEnded(sid)` / `UserSessionsEnded(userID)`. It finds the session's relying parties (clients holding a code or refresh token with that `user_session_uuid` and a `backchannel_logout_uri`), and sends each a logout token with `aud` = that client, its per-client `sub` (`resolveUserSub`) and the `sid`.
- Wired in `internal/app`: `logoutNotifyingRefreshRepo` wraps the refresh-token repository, so every `RevokeBySession` / `RevokeByUserID` notifies first. That covers authn logout, sign out everywhere, password change and reset (they go through `refreshRevokerAdapter`) and RP-initiated logout (`OAuthSessionService`).
- Delivery dials only validated non-internal addresses (the jwks_uri dialer with the shared block-list), no proxy, no redirects; `isDeliverableLogoutURI` still requires https (http loopback only).
- Discovery advertises `backchannel_logout_supported` and `backchannel_logout_session_supported`.
- Test: `TestBackchannelLogout_SessionEndedNotifiesItsRelyingParties` (new behaviour; the old notifier had no caller or session API).
- Left open: admin disable/delete (`internal/user/service_user.go` revokes refresh tokens with raw SQL, bypassing the repository, so no notice); retry/outbox for failed deliveries; the inbound endpoint still validates against this server's key; front-channel logout.

## Fix 2026-11-28 (sweep)
- Admin disable (`SetStatus` and `Update` to a non-active status or identity change), admin delete (`DeleteByUUID`), admin password reset (`SetPassword`) and GDPR erasure (`AnonymizeUser`) revoke sessions and refresh tokens with SQL in their own transaction, so they bypassed `logoutNotifyingRefreshRepo`. They now call `UserSessionsEnded` on the back-channel logout notifier first (it finds the relying parties through the still-live tokens; delivery is async). New consumer interface `user.LogoutNotifier` + `UserService.SetLogoutNotifier`, wired in `internal/app/services.go` with the same notifier the refresh repository uses.
- Test: `TestUserService_SetStatus_DisableSendsBackchannelLogout` (the setter did not exist before, so it cannot build on the old code).
- Left open: retry/outbox for failed deliveries, the inbound `/oauth/logout/backchannel` receiver (TOK-015), front-channel logout.

## Fix 2026-11-28 (sweep 4)
- Not changed in code. Decisions: (1) delivery stays a single best-effort POST per relying party with the failure logged — Keycloak does the same and has no outbox; Cognito has no back-channel logout. (2) The inbound upstream receiver is TOK-015.
- Left open: front-channel logout (`frontchannel_logout_uri` is stored and editable in the console but never rendered). It needs the end-session flow to collect the session's relying parties before revoking, and a logout page that frames each URI (CSP `frame-src`) before redirecting — a feature of its own.

## Fix 2026-12-03
- **Front-channel logout (OIDC Front-Channel Logout 1.0):** new `OAuthSessionService.FrontchannelLogoutURIs` (`service_frontchannel_logout.go`). Before `EndSession` ends the session, it reads the session from the `id_token_hint`'s `sid` and finds the RPs that session authenticated to (code or refresh token with that `user_session_uuid`, same rule as back-channel) that registered a `frontchannel_logout_uri`. It adds `iss` and `sid` to each URI (Keycloak's "front channel logout session required", on by default) and keeps https only (http only on loopback, as for back-channel). When there are any, `/oauth/end_session` answers a small HTML page: one hidden iframe per URI, then a 2 s meta refresh to the validated post-logout redirect, or "You have been signed out" when there is none. The page has no script, and its own CSP allows framing those RP origins only (`frame-src`) and nothing else. Without front-channel RPs the response is unchanged (302 / JSON).
- Discovery: `frontchannel_logout_supported` and `frontchannel_logout_session_supported` are `true`.
- **Back-channel retry:** `deliverWithRetry` retries a transient failure (network error, 5xx, 429) after 2 s, 10 s and 30 s, inside the logout token's lifetime. A 4xx (RP rejected the token) is not retried. Retries run in the delivery goroutine, so a process restart drops a pending retry (marked as a `shortcut:` in the code; a durable outbox is the upgrade path). Keycloak has no retry at all.
- Preserved: RP-initiated logout semantics, cookie clearing, post-logout redirect validation, per-session back-channel targeting.
- Tests: `TestOAuthSessionService_FrontchannelLogoutURIs`, `TestOAuthSessionHandler_EndSession_FrontchannelPage`, `TestBackchannelLogout_RetriesTransientFailures` (503→200 retried once, 400 not retried, 502 gives up after the retries).
- Not verified in a browser: the identity SPA navigates top-level to `/api/v1/oauth/end_session`, so the page renders there; an RP whose logout page sends `frame-ancestors 'none'` or `X-Frame-Options: DENY` will not run inside the iframe (that is the RP's configuration, as with Keycloak).
