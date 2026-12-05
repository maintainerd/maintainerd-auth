# ECO-028: ID tokens use non-standard profile claim names (`first_name`, `last_name`, `phone`, `phone_verified`, `address` as a string) that contradict discovery's `claims_supported` and `/userinfo`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `internal/platform/jwt/jwt.go`, `internal/oauth/handler_discovery.go`, `internal/oauth/types.go` |
| Standard | OIDC Core 1.0 §5.1 (Standard Claims), §5.4 (scope → claims) |

## Summary
OIDC's standard claims are `given_name`, `family_name`, `middle_name`, `phone_number`, `phone_number_verified`, and `address` (a JSON object). Auth's ID token emits `first_name`, `last_name`, `phone`, `phone_verified`, `suffix`, and `address` as a plain string, and its default scope→claim map uses those names. Meanwhile discovery advertises `phone_number`/`phone_number_verified`, and `/userinfo` emits `phone_number`. Standard libraries (next-auth, Spring `OidcUser`, ASP.NET claim mapping, oidc-client-ts `profile`) therefore get no given or family name and no phone from the ID token, and see different data in the ID token and userinfo.

## Evidence
`maintainerd-auth/internal/platform/jwt/jwt.go:571-576`:
```go
var defaultScopeClaimMap = map[string][]string{
    "profile": {"name", "first_name", "middle_name", "last_name", "suffix", "birthdate", "gender", "picture"},
    "phone":   {"phone", "phone_verified"},
    "address": {"address"},
```
`jwt.go:768-781` (`addClaim("phone", …)`, `addClaim("first_name", …)`, `addClaim("last_name", …)`). `UserProfile.Address` is a `string` (`jwt.go:565`).

`maintainerd-auth/internal/oauth/handler_discovery.go:63-68`: `claims_supported` lists `phone_number`, `phone_number_verified`, `name`, `picture`, … and no `first_name`/`last_name`.

`maintainerd-auth/internal/oauth/types.go:270-271`: userinfo uses `json:"phone_number"` and `json:"phone_number_verified"`.

## Impact / failure scenario
Integrators' "Hello, {given_name}" and phone-based features are blank, and they write vendor-specific mappers. This is a minor friction compared with Auth0/Cognito, which emit standard names.

## Root cause
The claim names were taken from the internal profile model rather than from the OIDC vocabulary.

## Recommended fix
Emit `given_name`, `family_name`, `middle_name`, `phone_number`, `phone_number_verified`, and a structured `address` (`formatted` at minimum). Optionally keep the legacy names for one release behind a per-client flag. Align `defaultScopeClaimMap`, discovery `claims_supported`, and userinfo, and include `given_name`/`family_name` in userinfo too.

## Acceptance criteria
- [ ] For `scope=openid profile phone`, the ID token and userinfo carry identical standard claim names.
- [ ] Discovery `claims_supported` lists exactly the emitted names.

## Tests to add
- `jwt_test.go` golden ID token; `handler_userinfo_test.go` parity with the ID token.

## Related
ECO-008. Areas 02 and 06 (user profile model).

## Fix 2026-11-28 (sweep)
- Userinfo half: `given_name` / `family_name` added (see OAU-031); userinfo already used `phone_number` / `phone_number_verified`.
- Left open: `defaultScopeClaimMap` and the ID-token claim names in `internal/platform/jwt/jwt.go` (`first_name`→`given_name`, `last_name`→`family_name`, `phone`→`phone_number`, `phone_verified`→`phone_number_verified`, structured `address`). Not touched in this sweep because `internal/platform/*` is another fixer's area. Industry standard (Keycloak/Cognito): emit only the OIDC names; no legacy flag needed pre-release.

## Fix 2026-12-03
- Unchanged in code: this pass covered auth docs only. Checked on auth main: `defaultScopeClaimMap` (`jwt.go:648`) and the ID-token builder (`:849`) still emit `first_name` and the other maintainerd names.
- Docs (6c347b74): `docs/integration.md` §3 and the SPA guide tell integrators to read profile data from `/userinfo`, which uses the OIDC names.
- Left open: rename the ID-token claims in maintainerd-auth (the 2026-11-28 list).

## Fix 2026-12-05
Owner decision D8: ID token and userinfo use the OIDC Core §5.1 claim names. This is a clean switch with no aliases.

**Auth (commit cd3dfdcf):**
- `jwt.UserProfile` now has §5.1 fields. `UserProfile.Claims()` is the single mapping for both the ID token (`generateIDToken`) and userinfo (`handler_userinfo.go`, now `jwt.ScopedClaims`). Same scopes give the same claims.
- `first_name`, `last_name`, `suffix`, `phone` and `phone_verified` are gone.
- The `address` claim is an object filtered to `formatted`, `street_address`, `locality`, `region`, `postal_code` and `country` (`authctx.ProfileAddress`).
- `updated_at` is a number of seconds. `email_verified` and `phone_number_verified` are emitted whenever `email` or `phone_number` is.
- `defaultScopeClaimMap` follows §5.4:
  - `profile` → `name`, `family_name`, `given_name`, `middle_name`, `nickname`, `preferred_username`, `profile`, `picture`, `website`, `gender`, `birthdate`, `zoneinfo`, `locale`, `updated_at`
  - `email` → `email`, `email_verified`
  - `phone` → `phone_number`, `phone_number_verified`
  - `address` → `address`
  - We hold no data for `nickname`, `profile` or `website`, so they are never emitted.
- Discovery `claims_supported` is `jwt.ClaimsSupported`. `TestClaimsSupported_MatchesEmittedClaims` pins it to the keys of a fully populated ID token.
  - `scope` was dropped, because it is not an ID-token or userinfo claim.
  - `at_hash`, `provider_id`, `token_type`, `tenant_id` and `roles` were added.
- `jwt.HasStandardClaimType`: client `claim_mappers` (`SanitizeClientClaimMappers`) and WIF `attribute_mapping` (`buildExtraClaims`) drop a standard claim name whose value has the wrong JSON type.
- The OAuth user repo (`app/adapters_oauth.go`) now maps through `server.ToAuthUser` (exported from the middleware's `toAuthUser`) and preloads the default profile and `UserSetting`. The ID token now carries `middle_name`, `birthdate`, `gender`, `zoneinfo`, `locale` and `address` like userinfo. `AuthUser.Username` was added and feeds `preferred_username`.
- The direct-login (authn) and federation ID tokens use the same names. They carry only the data those user types hold: email, phone, `preferred_username`, `updated_at`, and `name` for authn.
- Introspection (RFC 7662 `username`) and the management or account REST DTOs are unchanged. They are not consumed as userinfo, and there is no `claims` request parameter to handle.
- `OAuthUserInfoResponseDTO` was removed (userinfo is now a claim map). Updated `docs/openapi.yaml` (the userinfo schema), `docs/integration.md` §3 and `docs/integration/spa.md`.

**Tests:**
- `jwt`: `TestGenerateIDToken_ScopeClaimSets` (per-scope claim set), `TestGenerateIDToken_StandardClaimTypes` (numeric `updated_at`, no legacy names), `TestClaimsSupported_MatchesEmittedClaims`, `TestHasStandardClaimType` and `TestSanitizeClientClaimMappers_DropsMistypedStandardClaims`.
- `oauth`: `TestOAuthUserInfoHandler_UserInfo_MatchesIDTokenClaims`; userinfo tests now decode a map.
- `federation`: `TestBuildExtraClaims_StandardClaimNeedsStandardType`.
- Integration `TestExternalClientRoundTrip`: ID-token/userinfo parity, no legacy names, numeric `updated_at`. Passed locally.
- No other integration or e2e test read the old names.

**Frontends:** no change. Console and identity run in cookie mode and never decode an ID token or call userinfo. Their `first_name`/`last_name` reads are the management and account API, which keeps its names.

**SDKs:**
- maintainerd-sdk (Go): no profile claim types (`auth.Claims` carries only `sub`, `tenant_id`, `scope` and `permissions`), so nothing changed.
- maintainerd-sdk-javascript: `normalizeAccountProfile` now reads only §5.1 names and adds `givenName` and `familyName`. The patch is ready at `/tmp/claude-1000/-home-reyco-xreyc-maintainerd/1d626efa-83f8-441b-864d-bd85c2505d13/scratchpad/d8-sdk-javascript.patch` and covers `src/profile.ts`, `src/profile.test.ts` and `src/storage.test.ts`. It was verified on a copy: tsc clean, 76 tests pass.
- **Left:** apply and commit that patch in maintainerd-sdk-javascript. The worktree sandbox refused all git commands in the SDK repos, so their `git status` could not be checked and neither repo was touched.

**DB:** none

## Fix 2026-12-05 (SDK)
maintainerd-sdk-javascript e71c505 (pushed to main): `normalizeAccountProfile` reads only the OIDC Core §5.1 names and adds `givenName`/`familyName`; tsc clean, 76 tests pass. maintainerd-sdk (Go) needs no change: `auth.Claims` carries only `sub`, `tenant_id`, `scope`, `permissions`.
