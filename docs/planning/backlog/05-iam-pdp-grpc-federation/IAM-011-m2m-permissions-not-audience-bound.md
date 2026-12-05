# IAM-011: client_credentials grants without an audience carry every permission from every API, and the requested scope is ignored

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (exchangeClientCredentials, in-flight file), `internal/app/adapters_oauth_client_perms.go` (in-flight file), `internal/client/client_matrix.go` |
| Standard | RFC 6749 §3.3/§4.4.2; RFC 9068 §2.2.3; plan/09 decision 8; NIST SP 800-53 AC-6 |

## Summary
The in-flight change filters m2m permissions to the requested API only when an audience is given. With no `audience`/`resource`, the token's `aud` is the client's own identifier and `permissions` becomes the union of every permission the client holds across every API. Under the in-flight per-service naming, that union can contain the same name from different services, indistinguishable from each other. The user-token path makes the opposite choice (no audience → no permissions). The grant also ignores `scope` entirely, so a machine client can never down-scope a token. It does so even though registration *requires* m2m clients to declare `allowed_scopes`.

## Evidence
Audience filter applied conditionally. `internal/app/adapters_oauth_client_perms.go:37-40` (and `:73-76` for roles)
```go
if audience != "" {
    direct = direct.Joins("JOIN apis a ON ca.api_id = a.api_id").
        Where("a.identifier = ? AND a.deleted_at IS NULL AND a.status = ?", audience, shared.StatusActive)
}
```
The user path returns nothing without an audience. `internal/oauth/service_token.go:1298-1302`
```go
if ... apiAudience == "" {
    return nil, nil
}
```
`req.Scope` is never read in `exchangeClientCredentials` (`service_token.go:575-676`). The token is minted with an empty scope (`:640-648`, `""  // no user scope for m2m`). Yet registration insists on scopes. `internal/client/client_matrix.go:115-122`
```go
// An empty allowed_scopes list means "all scopes permitted" ...
"a client using \"client_credentials\" must declare allowed_scopes; " +
```
There is no cap on the number of permission names in the claim, so token size grows with grants.

## Impact / failure scenario
A worker that needs only `reports:read` on API A, but holds grants on APIs A, B and C, receives one bearer token carrying all of them. A resource server that does not enforce `aud` (or that accepts the client's own identifier as an audience) treats B's and C's same-named permissions as its own. A leaked token is maximally privileged. Operators cannot issue narrow tokens.

## Root cause
Audience scoping was added to the m2m resolver as optional rather than as the rule. Scope handling for client_credentials was never implemented.

## Recommended fix
- No audience → no `permissions` claim (match the user path), or require `audience`/`resource` for clients holding any `client_permissions`/`client_roles`.
- Honour `scope` on client_credentials: validate it against `allowed_scopes` (`validateClientAllowedScopes`), stamp it, and when the scope names permissions, intersect `permissions` with it (RFC 6749 §3.3 "MAY issue ... narrower").
- Cap the claim size (refuse issuance, or require an audience, when it exceeds N entries).

## Acceptance criteria
- [ ] An audience-less m2m token contains no `permissions`, or issuance is refused.
- [ ] `scope=reports:read` produces a token limited to that permission, and an out-of-allowlist scope → `invalid_scope`.
- [ ] Tests cover the union case that exists today.

## Tests to add
- `adapters_oauth_client_perms_test.go`: a client with permissions on two APIs, no audience → empty set.
- `service_token_test.go`: client_credentials with a narrower scope → narrowed `scope` and `permissions`. Disallowed scope → `invalid_scope`.

## Related
IAM-003, IAM-012, IAM-023 (resolver errors swallowed). Area 02 (OAuth grant semantics).

## Fix 2026-11-28
- `exchangeClientCredentials` resolves `permissions` only when an `audience`/`resource` named a verified API. With none, the token (aud = the client's own identifier) carries no `permissions`, as on the user path. Core's control token (no audience) is unaffected: auth's gRPC authorizes it through the PDP, not the claim; Core's secret token names an audience and still gets its scoped permissions.
- Not done: honouring `scope` on client_credentials (validate against `allowed_scopes`, stamp it, intersect `permissions`) and a cap on the claim size. Both are behaviour additions worth a separate change.
- Tests: `TestOAuthTokenService_Exchange_ClientCredentials/no_audience_means_no_permissions_claim` (failed before the fix). The IAM-023 resolver-error test now names a linked audience.

---

## Fix 2026-11-28 (re-check)
`scope` on client_credentials is honoured on HEAD (commit a86b56ca: validated against allowed_scopes, stamped, `invalid_scope` outside it). Left open: intersecting `permissions` with permission-named scopes, and capping the claim size. Both are changes to `exchangeClientCredentials` (an access-token mint site, ARC-022) and to the client permission resolver (ARC-005). The exact change: after `resolvePermissions(audience)`, when `grantedScopes` names any permission, keep `perms ∩ grantedScopes`; refuse issuance (`invalid_target`) when `len(perms)` exceeds a cap (for example 256).

## Fix 2026-11-28
Commit d0a1608b. In `exchangeClientCredentials`, after `ResolvePermissions(audience)`, an explicit `scope` that names permissions narrows the claim with `scopedPermissions`. A scope token with `:` names a permission (permission names always have one; OIDC scopes never do). An omitted scope keeps every grant, as today. A claim over `maxPermissionsClaim` (256) is refused with `invalid_target`.
Test: `TestExchangeClientCredentials_PermissionsFollowScope` (narrowed, omitted, oversized). The narrowed and oversized cases fail on the old code (overlay).
