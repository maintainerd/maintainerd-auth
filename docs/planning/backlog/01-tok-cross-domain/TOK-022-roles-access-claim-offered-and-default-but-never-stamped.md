# TOK-022: The `roles` access-token claim is offered in the console and on by default, but no access token ever carries it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code). Open question: whether `roles` should also apply to `client_credentials` tokens (no user, so probably not). To confirm at runtime: leave the tenant token settings at default (`roles` ticked under "Access Token Claims"), log in a user who has roles, decode the access token. Expect `tenant_id` and no `roles`; the ID token has `roles`. |
| Mode | Both |
| Component | `internal/oauth/service_security_policy.go` (`oauthAccessTokenOptions`), `internal/authn/service_security_policy.go` (`tokenAuthContextWithPolicy`), `internal/secpolicy/defaults_setting.go`, `web/console/src/pages/security/token/TokenConfigPage.tsx` |
| Standard | RFC 9068 §2.2.3.1 (roles/groups in JWT access tokens) |
| Found | Re-audit 2026-11-28 |

## Summary
The tenant token settings page offers two "Access Token Claims", `roles` and `tenant_id`, described as "Extra claims injected into the access token", and both are on by default. The backend honours only `tenant_id` for access tokens. The `roles` entry is read and silently ignored on both the OAuth path and the first-party login path, while the ID-token builder handles both values. An external API that follows the console and authorizes on `roles` gets nothing and denies every user.

## Evidence
1. Console: `web/console/src/pages/security/token/TokenConfigPage.tsx:33-42` (`KNOWN_CLAIMS` = `roles`, `tenant_id`; comment says "these are the server-resolved authorization/tenancy claims the backend accepts"), defaults at `:60` and `:74`, card text "Extra claims injected into the access token".
2. Default policy: `internal/secpolicy/defaults_setting.go:56-57` (`additional_access_token_claims: ["roles", "tenant_id"]`).
3. OAuth access tokens: `internal/oauth/service_security_policy.go:96-108` — the `switch` has only `case "tenant_id"`.
4. First-party access tokens: `internal/authn/service_security_policy.go:118-126` — same, only `case "tenant_id"`.
5. ID tokens do it right: `internal/oauth/service_token.go:1241-1260` handles `tenant_id` and `roles` (`params.ExtraClaims["roles"] = userRoles`).
6. `roles` is a reserved claim (`internal/platform/jwt/reserved_claims.go:26`), so a client claim mapper cannot add it either; the policy entry is the only way.

## Impact / failure scenario
An operator keeps the defaults, builds an API on another domain and checks `roles` in the access token, as the console says it will be there. Every request is denied. The ID token does contain `roles`, which tempts the developer to send the ID token as a bearer instead — exactly what TOK-008 warns against.

## Root cause
The access-token builders were written for `tenant_id` only; `roles` was added to the UI and defaults but not to the two builders.

## Recommended fix
Add a `case "roles"` to both access-token builders, using the same user-role source the ID token uses (`roleNames(user)`), skipped when there is no user (client_credentials). Keep: the `permissions` array (API-audience tokens), `tenant_id` stamped last via `TenantUUID`, the reserved-claim rule, and the console's two-option list. If the owner instead decides access tokens must not carry roles, remove `roles` from the access-token list in the console and defaults rather than leaving a dead option.

## Acceptance criteria
- [ ] With `roles` selected, OAuth (authorization_code, refresh) and first-party access tokens for a user with roles carry `roles`.
- [ ] With `roles` unselected, they do not.
- [ ] client_credentials tokens are unchanged.

## Tests to add
- `oauthAccessTokenOptions` / `generateTokens` test: policy with `roles` → claim present with the user's role names.
- `tokenAuthContextWithPolicy` test: same for the first-party path.
- Console test: the option text matches what the backend stamps.

## Related
TOK-008 (ID vs access token), ECO-008 (SDK claim contract).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Not changed (branch `worktree-agent-a0cc963cf0d85887d`).** Both builders lack the user: `oauthAccessTokenOptions(repo, client)` (`internal/oauth/service_security_policy.go`) and `tokenAuthContextWithPolicy(...)` (`internal/authn/service_security_policy.go`). Stamping `roles` means passing the user's role names in from the mint sites, which ARC-022 owns.
**Exact change for ARC-022:** add `case "roles":` to both switches, fed with the same role names the ID token uses (`roleNames(user)`), only when a user is present (not client_credentials). On the OAuth path the user is known at `service_token.go` (the `oauthAccessTokenOptions` call near line 1386) and `service_token_exchange.go:210`; on the first-party path set `ExtraAccessClaims["roles"]` where `generateTokenSetWithAuthContext` has the user. Keep `tenant_id` via `TenantUUID` and the reserved-claim rule.

## Fix 2026-11-28 (after the ARC-022 rebase, commit `ef1403df`)
**Changed.**
- OAuth: `oauthAccessTokenOptions(repo, client, userRoles)` stamps `roles` when the policy lists it and there are role names. User grants (code, refresh, device, CIBA) pass `roleNames(user)`, the ID token's source; client_credentials and token exchange pass nil.
- First party: `tokenAuthContextWithPolicy` sets a `roles` placeholder, as it does for `tenant_id`; `generateTokenSetWithAuthContext` replaces it with the names from `tokenAuthContext.Roles` (the service's `UserRepository.FindRoles`), or drops it. Login, SMS login, register and refresh set `Roles`.
- Kept: `permissions` on API-audience tokens, `tenant_id` via `TenantUUID`, the reserved-claim rule (client mappers still cannot add `roles`), the console's two options.
**Tests** (fail without the fix): `TestOAuthAccessTokenOptions_RolesClaim`, `TestGenerateTokenSet_RolesAccessClaim`.
**Not covered.** Federation (`internal/idp`) tokens do not read the tenant token policy at all (neither `tenant_id` nor `roles`); that predates this ticket.
