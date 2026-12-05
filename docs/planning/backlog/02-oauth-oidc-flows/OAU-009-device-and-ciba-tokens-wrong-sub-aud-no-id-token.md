# OAU-009: Device-code and CIBA grants mint tokens with sub=user UUID and aud=issuer, no ID/refresh token, and skip client↔IdP reachability

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28) — including the userinfo/protected-route 401: users are resolved only by `user_identities.sub` (`internal/user/repository_user.go:211-224`), and self-registered identities get a random sub (`internal/authn/service_register.go:571,773`), so a `sub = user_uuid` device/CIBA token resolves to no user |
| Mode | Both |
| Component | `internal/oauth/service_device.go` (`ExchangeToken`), `internal/oauth/service_ciba.go` (token exchange + `Initiate`) |
| Standard | RFC 8628 §3.5, OIDC CIBA Core §10.1.1 (ID Token REQUIRED in token response), §13 (`unknown_user_id`), RFC 9068 §2.2 (`aud`), RFC 8707 |

## Summary
The device and CIBA grants do not use the shared `generateTokens` path. They sign an access token with `sub = users.user_uuid` (the authorization-code grant uses the per-client `user_identities.sub`), `aud = APP_PUBLIC_HOSTNAME` (the AS itself, not the client or an API), return no ID token even when `openid` is granted (CIBA requires one), never issue a refresh token for `offline_access`, and skip `resolveUserSub`, which is the check that the user's identity provider is connected to the client.

## Evidence
`internal/oauth/service_device.go:353-366`:
```go
user, err := s.userRepo.FindByID(*record.UserID)
...
issuer := config.AppPublicHostname
accessToken, err := jwt.GenerateAccessTokenWithOptionsContext(
    ctx,
    user.UserUUID.String(),
    strings.Join([]string(record.Scope), " "),
    issuer,
    issuer,           // audience
```
`internal/oauth/service_ciba.go:353-371` is identical; its response DTO carries only access_token/token_type/expires_in/scope (`:391-396`). Compare `internal/oauth/service_token.go:281` (`resolveUserSub`) and `:984-991` (`aud` = client identifier or requested API).

`user_identities.sub` is a random UUID distinct from `users.user_uuid` for self-registered users (`internal/authn/service_register.go:571,773`, `internal/authn/service_login.go:1015`); user resolution on authenticated endpoints is by `user_identities.sub` (`internal/user/repository_user.go:211-224`, `internal/app/adapters_oauth.go:147-170`). `resolveUserSub`'s purpose is documented at `internal/app/adapters_oauth.go:261-266` ("a client refused at login could still mint tokens here").

CIBA user lookup answers `invalid_request: no user found for the provided login_hint` (`service_ciba.go:116`) — an enumeration oracle instead of CIBA's `unknown_user_id`.

## Impact / failure scenario
- RP receives `sub=<user_uuid>` from a device login and `sub=<identity sub>` from a browser login for the same user → duplicate accounts / failed account linking.
- Resource servers validating `aud` against their API identifier (or the client_id) reject device/CIBA tokens; `audience`/`resource` cannot be requested.
- CIBA RPs following the spec expect `id_token`; validation fails. Device-flow CLIs requesting `offline_access` must re-authenticate after every access-token expiry.
- A user whose IdP connection to the client is disabled can still obtain tokens for that client via device/CIBA.

## Root cause
Device and CIBA issuance were implemented as separate minting code paths instead of reusing `generateTokens` and `resolveUserSub`.

## Recommended fix
Refactor both `ExchangeToken` methods to: resolve `sub` with `resolveUserSub(userID, clientID)` (fail `invalid_grant` if unreachable), persist `audience`/`resource` at initiation (validated with `resolveRequestedAudience`), and call `generateTokens(...)` with the device/CIBA subject type and no session, so ID token (when `openid`), refresh token (when `offline_access`), DPoP binding and permissions behave like the code grant. Return `unknown_user_id` for unknown CIBA hints.

## Acceptance criteria
- [ ] For the same user/client, device, CIBA and authorization-code tokens carry the same `sub`.
- [ ] `aud` is the client_id, or the requested API when `audience`/`resource` is sent and allowed.
- [ ] CIBA (and device) token responses include a valid `id_token` when `openid` is in scope.
- [ ] `offline_access` yields a refresh token.
- [ ] Device/CIBA token for a user whose provider is not connected to the client → `invalid_grant`.

## Tests to add
- Service tests asserting `sub`, `aud`, `id_token` presence and refresh token for both grants.
- Unreachable-identity test for both grants.
- CIBA unknown hint → `unknown_user_id`.

## Related
OAU-008 (polling throttled), OAU-015 (device/CIBA validation error shape), OAU-005 (status checks).

## Re-audit 2026-11-28
The Likely part is now traced: `UserContextMiddleware` → `FindBySubAndClientID` joins `user_identities.sub = ?` only (`internal/user/repository_user.go:211-224`); device/CIBA tokens carry `sub = users.user_uuid` (`internal/oauth/service_device.go` ExchangeToken, `service_ciba.go` same block) while self-registration stores `Sub: uuid.New()` (`internal/authn/service_register.go:571,773`). Result: `401 "User not found"` on `/oauth/userinfo` and every user-context route. Not run end-to-end (no test run in this re-audit).

## Fix 2026-11-28
- Device and CIBA `ExchangeToken` now resolve `sub` with the same `resolveUserSub(userIdentityRepo, userID, clientID)` as the code/refresh grants (method on the token service now delegates to a package function in `service_token.go`). The token carries the per-client `user_identities.sub`, so `UserContextMiddleware`/userinfo resolve the user. A user whose provider is not reachable by the client now gets `invalid_grant`.
- CIBA service takes `UserIdentityRepository` (constructor + `internal/app/services.go` wiring).
- `aud` was already the client (ARC-022), unchanged.
- Tests: `TestOAuthDeviceService_ExchangeToken/success`, `TestOAuthCIBAService_ExchangeToken/success` (assert `sub == identity sub`), `TestDeviceAndCIBAExchange_UnreachableIdentity/{device,ciba}`. All four fail against the old code (overlay).
- Left open: ID token for `openid`, refresh token for `offline_access`, audience/resource at initiation, CIBA `unknown_user_id` (would need moving both grants onto `generateTokens`).

## Fix 2026-11-28
- (Second pass) Device and CIBA now mint through `generateTokens` (`issueSessionlessUserTokens`), with their sub_type and the approval-time acr/amr: an ID token when `openid` was granted, a refresh token for `offline_access`. Device/CIBA services take the refresh-token repository (constructor + `internal/app/services.go`).
- New column `oauth_refresh_tokens.subject_type`: a sessionless family keeps sub_type device/ciba (and its acr/amr) on refresh, so refreshed tokens still pass session validation without a `sid`.
- DB: `ALTER TABLE oauth_refresh_tokens ADD COLUMN subject_type TEXT;`
- Tests: `TestSessionlessGrants_IDTokenAndRefreshToken/{device,ciba,refresh_of_a_device_family_keeps_sub_type}`. device and ciba failed against the old services (overlay).
- Left open: audience/resource at initiation (aud stays the client), CIBA `unknown_user_id`.

## Fix 2026-11-28 (sweep)
- CIBA initiate answers `unknown_user_id` (400, CIBA Core 1.0 §13) when `login_hint` identifies no user, instead of `invalid_request` (`internal/oauth/service_ciba.go`). The client is authenticated before this point, so the code reveals nothing an unauthenticated caller could not already probe.
- Test: `TestOAuthCIBAService_Initiate/user_not_found_by_login_hint` now asserts the code (fails on the old code).
- Left open: `audience`/`resource` at device and CIBA initiation needs an audience column on the device/CIBA request tables (migrations are another fixer's area this sweep).

## Fix 2026-11-28 (sweep 4)
- Not changed: device/CIBA audience is assigned to the architecture fixer this sweep (brief: "device/CIBA audience").

## Fix 2026-12-03
- Re-verified on HEAD, no code change: commit `72569019` (ARC-022) already added `audience`/`resource` (RFC 8707) at device authorization and CIBA initiation. Both call `resolveRequestedAudience` (verified against the client's linked APIs, `invalid_target` otherwise), store it on the device-code / CIBA request row and mint it as the token `aud` at exchange.
- Tests already on main: `TestDeviceAuthorize_Audience/*`, `TestCIBAInitiate_Audience/*`, `TestDeviceAndCIBAExchange_StoredAudienceIsTheTokenAud/{device,ciba}` (`internal/oauth/device_ciba_audience_test.go`).
- Every item of the ticket is now closed (sub, ID/refresh token, `unknown_user_id`, audience).
