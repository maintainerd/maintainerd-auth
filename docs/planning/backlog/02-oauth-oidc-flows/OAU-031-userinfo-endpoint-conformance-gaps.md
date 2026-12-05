# OAU-031: UserInfo endpoint deviates from OIDC Core §5.3 (no POST, no openid check, non-RFC 6750 401, sparse claims)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/routes.go`, `internal/oauth/handler_userinfo.go`, `internal/platform/middleware/jwt_middleware.go` |
| Standard | OIDC Core §5.3.1–§5.3.3, §5.4; RFC 6750 §3 (WWW-Authenticate on 401) |

## Summary
UserInfo is mounted for `GET` only (OIDC Core: the endpoint MUST support GET and POST); it returns claims for any access token without checking that `openid` was granted; unauthenticated/invalid-token responses come from `JWTAuthMiddleware` as the app envelope without `WWW-Authenticate: Bearer error="invalid_token"`; and the claim set for granted scopes is thin (`address` scope is granted by default but no `address` claim is ever returned; `profile` yields only `name`, `picture`, `updated_at`).

## Evidence
`internal/oauth/routes.go:91` — `r.Get("/userinfo", userInfoHandler.UserInfo)` (no POST).
`internal/oauth/handler_userinfo.go:33-61` — scope checks for email/phone/profile only; no `openid` requirement; no address. `internal/platform/middleware/jwt_middleware.go:104-107,113-115` — `resp.Error(w, 401, "No valid authentication found" / "Invalid or expired token", …)` without `WWW-Authenticate`. Baseline scopes include `address` (`internal/oauth/foundation.go:121-128`).

## Impact / failure scenario
- Clients configured for POST userinfo (some Spring/Keycloak adapters with `userInfoAuthenticationMethod=form`) get 405.
- A pure-OAuth access token (no `openid`) can read profile data via UserInfo.
- Libraries that drive token refresh off `WWW-Authenticate: Bearer error="invalid_token"` do not refresh.

## Root cause
UserInfo reuses the generic authenticated-route middleware and was implemented for the common GET path only.

## Recommended fix
Mount POST as well (token in header or `access_token` form body per RFC 6750 §2.2); require `openid` in the token scope (`403 insufficient_scope` otherwise); emit RFC 6750 `WWW-Authenticate` on 401/403 for this route; return standard `profile` claims available in the profile model (`given_name`, `family_name`, `preferred_username`, `locale`, …) and `address` when stored, or drop `address` from the baseline scopes.

## Acceptance criteria
- [ ] GET and POST both work; 401 carries `WWW-Authenticate: Bearer error="invalid_token"`.
- [ ] Token without `openid` → 403 `insufficient_scope`.

## Tests to add
- Handler tests for POST, missing openid, WWW-Authenticate header.

## Related
OAU-015 (error shapes), OAU-030 (scopes_supported). Area 01 (JWT middleware error format).

## Fix 2026-11-28
- UserInfo moved to its own route group, mounted for GET and POST. A `bearerChallenge` wrapper adds `WWW-Authenticate: Bearer error="invalid_token"` to any 401 from the auth middleware in front of it; the handler's own 401 sets it too.
- A token without `openid` gets `403 insufficient_scope` with `WWW-Authenticate: Bearer error="insufficient_scope", scope="openid"`.
- Token in the POST form body (RFC 6750 §2.2, optional) is not supported; header token only.
- Existing userinfo tests used `scope=profile` tokens; updated to `openid profile`.
- Tests: `TestUserInfoRoute_PostAndBearerChallenge`, `TestUserInfo_RequiresOpenIDScope`. Both failed before the fix.
- Left open: more `profile` claims and `address` (baseline still grants `address` with no claim; dropping it from the baseline would break RPs that request it).

## Fix 2026-11-28 (sweep)
- `/oauth/userinfo` with the `profile` scope now returns `given_name` (profile first name) and `family_name` (profile last name); discovery `claims_supported` lists both (`internal/oauth/handler_userinfo.go`, `types.go`, `handler_discovery.go`).
- Test: `TestOAuthUserInfoHandler_UserInfo_StandardNameClaims` (fails without the change).
- Left open: `middle_name`, `birthdate`, `gender`, `zoneinfo`, `locale` and a structured `address` need those profile fields on `authctx.AuthProfile` (loaded by the user-context middleware); the baseline still grants `address` with no claim.

## Fix 2026-11-28 (sweep 4)
- `/oauth/userinfo` with `profile` now also returns `middle_name`, `gender`, `birthdate` (`YYYY-MM-DD`) from the default profile and `zoneinfo`/`locale` from `user_settings` (`timezone`/`locale`). With the `address` scope it returns the OIDC structured `address` (Core §5.1.1) from `profiles.metadata.address` — an object as stored, a plain string as `{"formatted": …}`. This is the storage the profiles migration already documents for address; no schema change.
- `authctx.AuthProfile` carries the new fields (`authctx.ProfileAddress` parses the metadata); `internal/server/adapters_middleware.go` maps them; `userRepository.FindBySubAndClientID` preloads `UserSetting`. Discovery `claims_supported` lists the new claims.
- Without the `address` scope no address is returned; without `profile`, none of the profile claims.
- Test: `TestOAuthUserInfoHandler_UserInfo_ProfileAndAddressClaims` (fails on the old code: fields did not exist).
