# TOK-006: Federated issuer → IdP lookup ignores the tenant, so token federation for a shared issuer (Google, Microsoft, Auth0…) works for at most one tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code). To confirm at runtime: tenants A (older) and B each configure Google with token federation and their own allowed audience. B's Google ID tokens always get 401, or resolve against A's IdP row. |
| Mode | Both |
| Component | `internal/idp/repository_provider.go:143-155`; `internal/server/router.go:413-439`; `internal/platform/middleware/multi_issuer_middleware.go:40-72, 133-164`; `internal/idp/service_federated_principal.go` |
| Standard | RFC 7519 §4.1.1/§4.1.3 (iss + aud jointly identify the trust relationship); OWASP ASVS V4 (multi-tenant isolation) |

## Summary
The schema lets every tenant register the same upstream issuer: the unique index is on `(tenant_id, issuer)`. The multi-issuer middleware looks the IdP up by `iss` **alone** and caches the result per `iss`. GORM `First` orders by primary key, so the oldest tenant's IdP row always wins. Its status, `allow_token_federation` flag, allowed-audience list and tenant decide the outcome for everyone. Every other tenant's token federation for that issuer fails. If the winning tenant's admin lists another tenant's (public) client_id as an allowed audience, the other tenant's users are JIT-provisioned into, and authenticated as, the wrong tenant.

## Evidence
1. The schema allows duplicates across tenants. `database/migration/016_create_identity_providers_table.go:79`:
   `CREATE UNIQUE INDEX … uq_identity_providers_issuer ON identity_providers (tenant_id, issuer) …`
2. The lookup has no tenant predicate. `repository_provider.go:143-147` (its doc comment at :73-76 wrongly says issuer is unique):
   ```go
   err := r.DB().
       Where("issuer = ? AND status = ? AND deleted_at IS NULL", issuer, shared.StatusActive).
       First(&provider).Error
   ```
3. The middleware picks that single row, then applies its flags and its audience list (`multi_issuer_middleware.go:133-160`). The cache is keyed by `iss` only (`:58-72`).
4. The principal is provisioned into the chosen IdP's tenant (`service_federated_principal.go:80, 96, 129`: `TenantID: idp.TenantID`).

## Impact / failure scenario
- Tenant A enabled "Sign in with Google" (federation off) in 2025. Tenant B enables Google token federation today. Every B request with a Google ID token resolves A's row, fails `AllowTokenFederation`, and gets 401. B cannot fix it from its own console.
- Malicious tenant A adds B's Google OAuth client_id (visible in B's login URLs) to A's allowed audiences. B's users' Google tokens are then provisioned into tenant A (email, name and picture copied) and authenticated as A users. That is a cross-tenant disclosure.

## Root cause
The request carries no tenant context, and the design assumes `iss` is globally unique, which the schema deliberately does not enforce.

## Recommended fix
- Resolve candidates with `FindAllActiveByIssuer(iss)` and select the IdP whose allowed-audience list contains the token's `aud`/`azp`. If zero match, return 401. If more than one matches, return 401 and log a misconfiguration.
- Enforce uniqueness of `(issuer, allowed_audience)` across tenants at write time (`IDPAllowedAudience` create).
- If a request tenant is known (`RequestTenantFromContext`, or the client in TOK-005's token-exchange design), filter by it first.
- Key the cache by `(iss, aud)`.
- Fix the misleading comment at `repository_provider.go:73-76`.

## Acceptance criteria
- [ ] Two tenants federating the same issuer each authenticate their own users.
- [ ] One `(issuer, audience)` pair cannot be registered by two tenants.
- [ ] An ambiguous match is refused, never resolved arbitrarily.

## Tests to add
- Repository test: two tenants, same issuer, selection by audience.
- Middleware test: B's token resolves to B's IdP. With overlapping audiences the result is 401, never tenant A.
- Validation test: rejects a duplicate `(issuer, audience)` across tenants.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-024](../06-idp-users-privacy/IDP-024-mode-b-issuer-resolution-ignores-tenant.md)
TOK-005. See 05-iam-pdp-grpc-federation, 04-tenancy.

## Re-audit 2026-11-28
Confirmed (`internal/idp/repository_provider.go:143-153`). Small correction: the lookup filters `status = active`, so the winner is the oldest **active** IdP row for that issuer; an inactive row never decides. The rest of the ticket stands.

**Lead 2026-12-03:** fixed by MTN-014. Federated issuer lookup is now keyed on issuer plus audience; two tenants matching the same token get a 401, never a cross-tenant login.
