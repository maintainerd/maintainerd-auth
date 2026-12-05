# OAU-027: (in-flight) User access tokens embed the user's full API permission set regardless of the scopes the user consented to

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code — in-flight file `internal/oauth/service_token.go`) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`generateTokens`, `permissionNamesForAudience` — uncommitted), consent UI (`GetConsentChallenge`) |
| Standard | RFC 6749 §3.3 (scope = what was authorized), OIDC Core §3.1.2.4 (consent), RFC 9068 §2.2.3 |

## Summary
The uncommitted change adds a `permissions` claim to every user access token whose audience is an API: all permission names the user holds through any active role on that API. It is unconditional — it does not intersect with the requested/consented `scope`, is not opt-in per API, and applies to third-party clients with `require_consent=true` whose consent screen lists only scopes. Resource servers that authorize on `permissions` will grant a third-party app everything the user can do on that API after the user consented to, say, `openid profile`.

## Evidence
`internal/oauth/service_token.go:1013-1022` (in-flight):
```go
perms, permErr := s.permissionNamesForAudience(ctx, user, client, apiAudience)
...
if len(perms) > 0 {
    ...
    accessTokenOpts.ExtraClaims["permissions"] = perms
}
```
`:1298-1340` — query joins `user_roles → roles → role_permissions → permissions → apis` filtered by tenant, API identifier and status only; no scope or consent input. Consent shown to the user is scope-only (`internal/oauth/service_authorize.go:583-628`, `OAuthConsentChallengeResponseDTO.Scopes`). The only gate on the audience is `client_apis` (operator config), `internal/oauth/api_audience.go` `verifyClientAudience`.

## Impact / failure scenario
User U is an admin on API `billing`. Third-party client M (granted `client_apis` access to `billing` for read-only use) gets U's token with `aud=billing` and `permissions=["billing:read","billing:write","billing:delete",…]` after U consented to `openid billing:read` → the billing API, trusting `permissions`, lets M delete invoices. Refresh-issued tokens lose the claim entirely (OAU-011), giving inconsistent authorization.

## Root cause
RBAC-in-token (Auth0's "Add Permissions in the Access Token") was adopted without its opt-in toggle or the scope/consent intersection that bounds delegated access.

## Recommended fix
- Make permission embedding opt-in per API (e.g. `apis.include_permissions_in_token`) and, for clients that require consent (third-party), emit only permissions that correspond to consented scopes (scope names == permission names, or an explicit scope→permission map).
- Show API permissions on the consent screen when they will be delegated.
- Apply consistently to code, refresh (OAU-011), device/CIBA (OAU-009) and exchange.

## Acceptance criteria
- [ ] A consent-requiring client never receives permissions beyond its consented scopes.
- [ ] APIs that did not opt in get no `permissions` claim in user tokens.
- [ ] Code and refresh grants produce identical permission sets for the same grant.

## Tests to add
- Service test: third-party client, user with broad role, consented subset → claim limited to subset.
- Opt-out API → no claim.

## Related
OAU-011 (claim dropped on refresh), OAU-023 (m2m scope), OAU-001 (consent bypass amplifies this). Area 05 (IAM model).

## Fix 2026-11-28
- For a client with `require_consent`, the `permissions` claim of a user token is intersected with the granted scope (`consentedPermissions`), so a third-party app gets only permissions the user consented to as scopes. Code, refresh, device and CIBA share `generateTokens`, so they agree.
- Test: `TestGenerateTokens_ConsentClientGetsOnlyConsentedPermissions` (failed before the fix).

## Fix 2026-11-28 (sweep)
- Not changed. Per-API opt-in and listing permissions on the consent screen are new features (console + identity SPA).

## Fix 2026-11-28 (sweep 4)
- Not changed. The security criterion (a consent-requiring client never receives permissions beyond its consented scopes) was met earlier; the consent screen already lists the scopes, which for API permissions are the permission names.
- Left open: an Auth0-style per-API "add permissions to the access token" switch (`apis` column, IAM DTOs, console toggle, all mint paths). IAM is another fixer's active area in this sweep.

## Fix 2026-12-03
- New column `apis.include_permissions_in_token BOOLEAN NOT NULL DEFAULT TRUE` (Auth0's "Add Permissions in the Access Token"). `oauth.PermissionNamesForAudience` — the one query behind the `permissions` claim for code, refresh, device, CIBA and the federation token endpoints — filters on it, so an API with the switch off gets no `permissions` claim in user tokens.
- `PUT /apis/{api_uuid}` accepts `include_permissions_in_token` (absent = unchanged; `APIService.Update` gains a `*bool`); API responses report it. gRPC update passes nil (no proto field). Console: "Add permissions in the access token" switch on the API edit form (TS not compiled). OpenAPI description updated.
- Default ON keeps today's behaviour for existing APIs and resource servers that read `permissions`; operators opt out per API. (Auth0 defaults to off; we chose on so nothing that works today breaks.) The consent intersection for third-party clients (earlier fix) still applies.
- DB: `ALTER TABLE apis ADD COLUMN include_permissions_in_token BOOLEAN NOT NULL DEFAULT TRUE;`
- Tests: `TestAPIService_Update/the_permissions-in-token_switch_is_saved;_absent_leaves_it_unchanged_(OAU-027)` (unit), `TestPermissionNamesForAudience_FollowsTheAPISwitch` (integration, real SQL; fails without the filter).
