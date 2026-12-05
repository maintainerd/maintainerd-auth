# ECO-018: The `client_credentials` grant silently ignores the requested `scope` and omits `scope` from the response, so M2M authorization lives only in the non-standard `permissions` claim

> 🔁 **Duplicate of [OAU-023](../02-oauth-oidc-flows/OAU-023-client-credentials-ignores-scope.md)** (lead review 2026-10-15). Fix and track on OAU-023; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [OAU-023](../02-oauth-oidc-flows/OAU-023-client-credentials-ignores-scope.md) |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `internal/oauth/service_token.go` (`exchangeClientCredentials`); maintainerd-sdk `tokensource.go`; maintainerd-sdk-javascript `src/credentials.ts` |
| Standard | RFC 6749 §4.4.2/§4.4.3 and §3.3 (AS MUST include `scope` in the response if it differs from the request); RFC 9068 §2.2.3 |

## Summary
For `client_credentials`, auth always mints `scope: ""`, regardless of the requested `scope` or the client's `allowed_scopes`, and returns no `scope` member in the token response. Both SDKs expose a `scopes` option that is therefore a no-op, with no error. Mainstream resource-server frameworks authorize M2M calls from the `scope` claim (Spring `SCOPE_x` authorities, ASP.NET `scope` policies, express-oauth2-jwt-bearer `requiredScopes`). With maintainerd tokens those checks always fail, and each RS must write a custom mapper for the vendor-specific `permissions` array, which is present only when an `audience` was requested.

## Evidence
`maintainerd-auth/internal/oauth/service_token.go:639-647`:
```go
accessToken, err := oauthTokenGenerateAccessTokenWithOptionsContext(
    ctx,
    subject,
    "", // no user scope for m2m
    issuer, audience, identifier, providerID, opts,
)
```
`service_token.go:671-675`. The response carries no `Scope`:
```go
return &OAuthTokenResult{ AccessToken: accessToken, TokenType: "Bearer", ExpiresIn: expiresIn }, nil
```
The SDKs send it anyway: `maintainerd-sdk/tokensource.go:92-94` (`form.Set("scope", …)`) and `maintainerd-sdk-javascript/src/credentials.ts:137`.

## Impact / failure scenario
A backend team protects an endpoint with `@PreAuthorize("hasAuthority('SCOPE_orders:write')")` and gets 403 for every service caller, even though the token request asked for `orders:write` and auth returned 200. An RS that only checks scope and not audience may treat the empty-scope token as "basic access".

## Root cause
M2M authorization was modelled entirely through IAM permissions (client_roles/client_permissions → `permissions` claim). The OAuth scope channel was dropped rather than mapped.

## Recommended fix
- Validate the requested `scope` against the client's `allowed_scopes` (`validateClientAllowedScopes`) and stamp the granted subset into the `scope` claim and response. Or, when an API audience is requested, project the resolved permissions into `scope` as well (Auth0 behaviour). Return `invalid_scope` for disallowed values instead of silently dropping them.
- Document the M2M claim contract (see ECO-008).
- **Ordering constraint:** land this together with ECO-019. Core and the SDK currently treat any `scope` value as an IAM permission, so putting `allowed_scopes` into M2M tokens before ECO-019 is fixed would let client configuration grant permissions.

## Acceptance criteria
- [ ] `client_credentials` with `scope=a b` and `allowed_scopes ⊇ {a,b}` returns `scope: "a b"` in both the token and the response.
- [ ] A disallowed scope returns `invalid_scope`.

## Tests to add
- `service_token_test.go`: client_credentials scope granted, filtered, and rejected cases.

## Related
ECO-008, ECO-017, ECO-019. Area 02.
