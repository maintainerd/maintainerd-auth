# IAM-012: User access tokens carry every permission the user holds on the audience API, regardless of which client asked or what the user consented to

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (permissionNamesForAudience, generateTokens; in-flight file) |
| Standard | RFC 6749 §3.3; RFC 9068 §2.2.3.1; OAuth 2.0 Security BCP (RFC 9700) §2.3 "privilege restriction" |

## Summary
The in-flight `permissionNamesForAudience` stamps the full set of the user's role permissions for the audience API into every access token. It does not intersect them with the requesting client's grants (`client_apis` / `client_permissions`), with the scopes requested, or with the scopes the user consented to. A third-party client the user signed into with `openid profile` receives a token carrying, for example, `orders:delete` for that API, if the user happens to hold it.

## Evidence
`internal/oauth/service_token.go:1307-1320` (in-flight)
```go
Joins("JOIN role_permissions ON role_permissions.permission_id = permissions.permission_id").
Joins("JOIN roles ON roles.role_id = role_permissions.role_id").
Joins("JOIN user_roles ON user_roles.role_id = roles.role_id").
Where("user_roles.user_id = ?", user.UserID).
...
Where("apis.identifier = ?", apiAudience).
```
There is no `client_permissions`/`client_apis` join and no use of `scope`. The result is written unconditionally. `service_token.go:1013-1022`
```go
perms, permErr := s.permissionNamesForAudience(ctx, user, client, apiAudience)
...
accessTokenOpts.ExtraClaims["permissions"] = perms
```
The audience itself is verified against `client_apis` (`api_audience.go:147-171`), but only as a yes/no gate.

## Impact / failure scenario
Least privilege for delegated access is lost. The blast radius of any client's token theft equals the user's full API entitlement. Consent screens understate what an app can do.

## Root cause
Permissions are modelled per user only. The client's API grant was treated as an audience allow-list rather than as a permission ceiling.

## Recommended fix
- Intersect: user permissions ∩ client's `client_permissions` for that API (when any are configured) ∩ requested/consented scopes that map to permissions.
- Document the rule (Auth0 RBAC: "scope = requested ∩ user permissions").
- Cap the claim size, as in IAM-011.

## Acceptance criteria
- [ ] A client limited to `orders:read` on API X never receives `orders:delete` in a user token, even if the user holds it.
- [ ] With scopes requested, `permissions` ⊆ requested scopes.

## Tests to add
- `service_token_test.go`: user holds {read, delete}, client granted {read} → token has {read}. Scope `orders:read` → {read}.

## Related
IAM-011, IAM-003. Area 02 (consent and scope handling).

## Fix 2026-11-28 (not done)
Not changed: `permissionNamesForAudience` is the user-permission resolver ARC-005 is converging. The exact change: in that query, when the client has any `client_permissions` rows for the API, add `JOIN client_permissions cp ON cp.permission_id = permissions.permission_id AND cp.client_id = ?`. Then, when the granted scope names permissions, intersect with them.

## Fix 2026-11-28
Commit d0a1608b.
- `oauth.PermissionNamesForAudience` takes `clientID`. When the client has any `client_permissions` rows on the API (through `client_apis`), only those permissions are kept. A client with none on the API is not limited. The idp federation token path passes `client.ClientID` through `TokenAudienceResolver.PermissionNames` (signature change in `idp/deps.go`, a one-line call site, and the test mock).
- The permission-named scopes narrow the user claim for non-consent clients too (consent clients already used `consentedPermissions`). The same 256 cap applies.
- Tests: `TestGenerateTokens_UserPermissionsFollowScopeAndClientGrants` (fails on the old code). The existing `access token carries only requested API audience permissions` test now expects the two `clientID` args.
- Packages: oauth, idp and app pass.
