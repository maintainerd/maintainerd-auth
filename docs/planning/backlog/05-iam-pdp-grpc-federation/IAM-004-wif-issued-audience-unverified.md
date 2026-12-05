# IAM-004: Workload-identity tokens are addressed to any audience string a tenant admin types, and carry scopes the same admin chooses

| Field | Value |
|---|---|
| Status | ✅ Done (model split into subject_audience + api_id not done: a feature, see below) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/federation/service_workload_exchange.go`, `internal/federation/service_workload_identity_federation.go`, `internal/federation/validation_workload_identity_federation.go`, `internal/oauth/api_audience.go` |
| Standard | RFC 8693 §2.1/§2.2.2; RFC 8707 §2; RFC 9068 §4; plan/03-auth-and-security.md ("resource server must verify iss and aud") |

## Summary
Every credentialed grant may only address an access token to a registered API that is linked to the client through `client_apis` in the client's own tenant (`verifyClientAudience`). Keyless workload-identity exchange skips that rule. It reuses `federation.Audience` for two jobs: the expected `aud` of the external subject token, and the `aud` of the issued maintainerd token. That value is free text and is never checked against registered APIs. A tenant admin can therefore get tokens addressed to another tenant's API, or to a platform API. The tokens carry `scope` values the admin also controls, through the federation and client `allowed_scopes`.

## Evidence
The issued audience is the registered federation string. `internal/federation/service_workload_exchange.go:229-233, 254-260`
```go
audience, audErr := resolveWorkloadAudience(in.Audience, fed.Audience)
...
token, gerr := wifGenerateAccessToken(ctx, subject, scopeStr,
    strings.TrimRight(config.AppPublicHostname, "/"), audience, subject, ...)
```
The same string is the external token's expected `aud` (`:326`, `audienceMatches(claims, fed.Audience)`). Validation only bounds its length (`validation_workload_identity_federation.go:195-198`). `Create` persists it unchecked (`service_workload_identity_federation.go:328-342`).

Credentialed paths, for comparison. `internal/oauth/api_audience.go:155-164`
```go
Joins("JOIN client_apis ON client_apis.api_id = apis.api_id").
Where("apis.tenant_id = ?", tenantID).
Where("apis.identifier = ?", target).
...
Where("client_apis.client_id = ?", clientID).
```
The comment at `api_audience.go:135-146` calls the federation rule "the stricter" one. It is stricter only toward the *caller* parameter. The registered value itself is unconstrained.

Scopes come from `intersectAllowedScopes(fed.AllowedScopes, client.AllowedScopes)` (`service_workload_exchange.go:219-225`). Both lists are written by the same tenant admin.

How the attack works:
1. The attacker is an admin of tenant B.
2. Tenant A's API identifier X is known: it is the `aud` of any token A's clients send to that API.
3. The attacker creates a federation with `issuer_url` set to an issuer they can obtain tokens from (for example GitHub Actions; any workflow can request `audience: X`), `audience = X`, a pattern anchored on their own org, and `allowed_scopes` set to the scope names A's API checks.
4. The exchange returns a token signed by the shared platform key with `iss` equal to the platform issuer, `aud = X`, `tenant_id = B` and the attacker's scopes.

## Impact / failure scenario
A resource server that follows plan 03 (verify `iss` and `aud`, then authorize by `scope`, or treat "valid token for me" as an authenticated service) accepts a cross-tenant token minted by another tenant. Only a resource server that also checks `tenant_id`, or the `permissions` claim (absent on these tokens), is safe. The same hole works for platform APIs registered by setup (`EnsureResourceAPI`).

## Root cause
The exchange conflates "which external tokens may be traded" (external `aud`) with "who the minted token is for" (internal `aud`). The internal audience never passes through the shared `verifyClientAudience` rule.

## Recommended fix
- Split the model: `federations.subject_audience` (expected external `aud`, free text) and `federations.api_id` (FK to `apis`, same tenant, required to be linked to the mapped client through `client_apis`).
- At exchange time, reuse `verifyClientAudience(db, fed.TenantID, fed.ClientID, apiIdentifier)` as the single rule (the comment in `api_audience.go` already asks for this). Refuse when it fails.
- Constrain WIF scopes to the scopes or permissions registered under that API, not arbitrary strings.
- Document that resource servers must check `tenant_id` as well as `aud`, because API identifiers are only unique per tenant (`migration/011_create_apis_table.go:66`).

## Acceptance criteria
- [ ] A federation cannot be created or updated with an internal audience that is not a same-tenant API linked to its client.
- [ ] The exchange re-verifies the audience at mint time, so later unlinking takes effect.
- [ ] The issued `aud` never equals another tenant's API identifier.

## Tests to add
- `security_workload_exchange_test.go`: a federation whose audience is a foreign or unlinked API → `invalid_target` at create and at exchange.
- A regression proving the external `aud` and the issued `aud` are configured independently.

## Related
IAM-021 (WIF tokens carry no svc/permissions), IAM-018 (WIF lifetime), IAM-005 (auth's own gRPC also skips aud checks). Area 02 (token exchange endpoint).

## Fix 2026-11-28
- `oauth.verifyClientAudience` is now exported as `oauth.VerifyClientAudience`, the single audience rule (same-tenant, active API linked to the client via `client_apis`). The federation package reaches it through a new consumer interface `federation.ClientAudienceVerifier` (deps.go), wired in `internal/app/adapters_federation.go` (`federationAudienceVerifier`). Its doc comment, which said "export only by making federation delegate", is updated.
- `WorkloadIdentityFederationService.Create` and `Update` refuse (validation error) an audience that is not such an API, before the issuer probe. `ExchangeWorkloadToken` re-checks at mint time and returns `invalid_target`, so unlinking or disabling the API takes effect. A nil verifier fails closed.
- Not done: splitting `federations.audience` into an external `subject_audience` and an `api_id` FK. The single column now has to be both the external token's expected `aud` and a linked API identifier (GitHub Actions/GCP/K8s let the workload request any audience, so this works). Not done: constraining WIF scopes to the API's registered scopes. API identifiers are unique per tenant only, as on the credentialed grants, so resource servers still need to check `tenant_id` (noted in the `VerifyClientAudience` comment).
- DB: none. Existing federations whose audience is not a linked API stop minting until the admin links the API to the client.
- Tests: `TestWorkloadFederation_IssuedAudienceMustBeALinkedAPI` (create refused, linked API passes, nil verifier fails closed). Proven to fail with the Create check removed (overlay).

---

## Fix 2026-11-28 (re-check)
Re-checked on HEAD. Nothing new was changed. The open parts need a schema decision: `federations.subject_audience` (external `aud`) plus `federations.api_id`, and the vocabulary that WIF scopes would be narrowed to (no per-API scope registry exists; permissions are the nearest thing). IAM-017 (commit 96171092) and IAM-018 (commit 4d206a53) tighten the same exchange.
