# IDP-024: Mode B (direct token federation) picks the identity provider by `iss` across all tenants — first row wins — so shared issuers (Google, Entra, a shared Auth0) are misrouted or rejected

> 🔁 **Duplicate of [TOK-006](../01-tok-cross-domain/TOK-006-federated-issuer-lookup-ignores-tenant.md)** (lead review 2026-10-15). Fix and track on TOK-006; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-006](../01-tok-cross-domain/TOK-006-federated-issuer-lookup-ignores-tenant.md) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go` (`buildMultiIssuerMiddleware`), `internal/idp/repository_provider.go` (`FindByIssuer`), `internal/idp/service_federated_principal.go` |
| Standard | OIDC Core §3.1.3.7 (validate `iss` *and* `aud` against the specific client registration); multi-tenant isolation |

## Summary
Issuers are unique only per tenant (two tenants may both configure `https://accounts.google.com`). The Mode B resolver nevertheless resolves the IdP with `FindByIssuer(iss)`, which returns the first active row for that issuer in **any** tenant without filtering on `allow_token_federation`. If the lowest-id row belongs to a tenant that did not enable token federation, every other tenant's Mode B for that issuer is rejected; if it belongs to another tenant that did, tokens are validated against the wrong tenant's `provider_client_id` (rejected) — or, when tenants share an upstream client id, principals are JIT-provisioned into the wrong tenant. The choice is cached for 5 minutes per issuer.

## Evidence
`internal/idp/repository_provider.go:143-147`
```go
func (r *identityProviderRepository) FindByIssuer(issuer string) (*IdentityProvider, error) {
	var provider IdentityProvider
	err := r.DB().
		Where("issuer = ? AND status = ? AND deleted_at IS NULL", issuer, shared.StatusActive).
		First(&provider).Error
```
`internal/platform/database/migration/016_create_identity_providers_table.go` — `uq_identity_providers_issuer ON identity_providers (tenant_id, issuer)` ("different tenants may federate to the same remote issuer").
`internal/server/router.go:414-427` — lookup by issuer only; `internal/platform/middleware/multi_issuer_middleware.go:134-145` — rejects if *that* row lacks `AllowTokenFederation`, caches by `iss`.
`internal/server/router.go:441-446` — the resolver reloads by id and calls `ResolvePrincipal`, which provisions into `idp.TenantID` (`service_federated_principal.go:126-131`) and does not re-check `Status`/`AllowTokenFederation` (a disabled provider keeps working for up to the 5-minute cache TTL).
Microsoft multi-tenant tokens carry `iss=https://login.microsoftonline.com/{tid}/v2.0`, which never equals a configured `…/common/v2.0`, so Mode B can never match them.

## Impact / failure scenario
- Token federation is silently broken for every tenant except the first one configured for a popular issuer.
- With a shared upstream client id across tenants (same company, several tenants), callers are provisioned and authorized in the wrong tenant.
- Disabling token federation or the IdP is not effective for up to 5 minutes.

## Root cause
The resolver treats `iss` as globally unique although the schema (correctly) does not; the request carries no tenant context to disambiguate, and `aud` is not used for selection.

## Recommended fix
1. Select candidates with `issuer = ? AND allow_token_federation AND status='active'`, then disambiguate by `aud`: pick the IdP whose `provider_client_id` (or allowed audience) is in the token's `aud`; if more than one tenant matches, reject (ambiguous) rather than guess. Optionally scope by the request's tenant host when present.
2. In `ResolvePrincipal`, re-check `Status == active && AllowTokenFederation` on the reloaded row.
3. For Microsoft multi-tenant providers, match on the authority template + `tid` allow-list (see IDP-007).
4. Cache by `(iss, aud)` and invalidate on IdP update.

## Acceptance criteria
- [ ] Two tenants with the same issuer and different client ids both get working Mode B.
- [ ] A token whose `aud` matches IdPs in two tenants is rejected.
- [ ] Disabling `allow_token_federation` takes effect on the next request.

## Tests to add
- Repository test: two tenants, same issuer, different `allow_token_federation`.
- Router/middleware test with a fake resolver: selection by `aud`, ambiguity rejection.
- `ResolvePrincipal` with `AllowTokenFederation=false` → Unauthorized.

## Related
- 🔁 Duplicate of TOK-006 (area 01) — Mode B issuer→IdP lookup ignores the tenant. This ticket adds the resolver-side re-check of `status`/`allow_token_federation` and the Microsoft multi-tenant issuer mismatch.
- Area 01 (JWT/middleware chain) — `MultiIssuerAuthMiddleware` ordering/caching.
- IDP-001 (identity matching inside the resolver), IDP-029 (Mode B accepts ID tokens as API credentials).
