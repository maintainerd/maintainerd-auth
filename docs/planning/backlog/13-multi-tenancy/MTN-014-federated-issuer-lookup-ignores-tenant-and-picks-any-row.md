# MTN-014: Direct token federation looks up the identity provider by issuer across all tenants and takes an arbitrary row, so two tenants using the same issuer (e.g. Google) break or cross each other

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (lookup traced in code; downstream reach of the federated context not fully traced) |
| Mode | Both |
| Component | `internal/idp/repository_provider.go` (`FindByIssuer`), `internal/platform/middleware/multi_issuer_middleware.go`, `internal/server/router.go` (`buildMultiIssuerMiddleware`), `internal/idp/service_federated_principal.go` |
| Standard | RFC 8725 §3.8/§3.10 (issuer + audience validation selects the trust relationship), MTN-001 item 7 |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Issuers are unique only per tenant (`uq_identity_providers_issuer ON (tenant_id, issuer)`). Many tenants will legitimately register the same issuer, such as `https://accounts.google.com`, GitHub Actions, or a shared Entra tenant. The multi-issuer middleware nevertheless resolves an external credential's IdP with `FindByIssuer(iss)`, which has no tenant filter, no `allow_token_federation` filter and no ordering, and takes `First`. The result, including "disabled", is cached per issuer for 5 minutes. Then:
- If the first row found is a tenant that has federation off, every other tenant's federation with that issuer fails.
- If it has federation on, a token meant for tenant B is resolved against tenant A's IdP and audience list. A's admin controls that list, and can add B's audience. The principal is then resolved or JIT-provisioned **in tenant A**.

## Evidence
`internal/idp/repository_provider.go:151-155`:
```go
err := r.DB().
	Where("issuer = ? AND status = ? AND deleted_at IS NULL", issuer, shared.StatusActive).
	First(&provider).Error
```
- `migration/016_create_identity_providers_table.go:91`: `uq_identity_providers_issuer ON identity_providers (tenant_id, issuer)`.
- `internal/platform/middleware/multi_issuer_middleware.go:139-151`: per-issuer cache. A row with `!AllowTokenFederation` is cached as nil.
- `:170-176`: the principal is resolved against that one IdP's audiences, and the user context is loaded in `principal.TenantID`.
- Wiring: `internal/server/router.go:400-412`.

## Impact
- **Availability:** one tenant registering Google without federation disables Google token federation for every other tenant, nondeterministically, depending on which row `First` returns.
- **Integrity:** a tenant admin who adds another tenant's OAuth client id to their own IdP's allowed audiences makes that tenant's users' Google ID tokens authenticate as JIT-provisioned users of the admin's tenant, and creates accounts there, whenever those tokens are presented to maintainerd.
- How far a federated `AuthContext` reaches depends on which routes skip `JWTAuthMiddleware`. That was not fully traced; the JIT side effect and the denial are confirmed.

## Root cause
The issuer is treated as globally unique when it is not. The trust relationship is really the (issuer, audience) pair, scoped to a tenant.

## Recommended fix
1. Select the IdP by **(issuer, audience)**:
   - Make `identity_provider_allowed_audiences` unique per (issuer, audience) across tenants, enforced by a unique index on a denormalised `issuer` column or via a trigger.
   - Look up `JOIN identity_provider_allowed_audiences … WHERE issuer = ? AND audience = ANY(token.aud) AND allow_token_federation AND status = 'active'`.
   - Return zero or one row; more than one is a 401 and logged.
2. Cache by (issuer, audience), not by issuer.
3. Until then, at minimum filter `allow_token_federation = TRUE` in the query, so a disabled row cannot shadow an enabled one, and add `ORDER BY identity_provider_id` for determinism.
4. Check the resolved tenant's status (MTN-003) before JIT provisioning.

Preserves: federation for single-tenant issuers, the audience allow-list, JIT rules, and the negative cache (now keyed by pair).

## Acceptance criteria
- [ ] Two tenants with the same issuer and different audiences each federate correctly, whatever the row order.
- [ ] A tenant cannot register an (issuer, audience) pair already registered by another tenant.
- [ ] A disabled IdP in one tenant does not affect another tenant's IdP with the same issuer.

## Tests to add
- `multi_issuer_middleware_test.go`: two IdPs with the same issuer, distinct audiences → each token resolves to its own tenant.
- Real Postgres: the duplicate (issuer, audience) across tenants is rejected.

## Related
IDP-* federation tickets, TOK-005, MTN-003, MTN-005.

## Fix 2026-12-03
This was not fixed on main (`git log` checked, TOK-006 is still open). The trust relationship is now the (issuer, audience) pair, as TOK-006 recommends.

- `IdentityProviderRepository.FindByIssuer` is replaced by `FindFederatedByIssuerAndAudiences(issuer, audiences)`. It returns only providers that are active, have `allow_token_federation = TRUE`, have that issuer, and allow one of the token's audiences. It is ordered and returns at most two rows. A disabled row can no longer shadow an enabled one.
- `MultiIssuerAuthMiddleware`: the lookup gets the token's `aud` list, and the cache is keyed by (issuer, audiences). More than one match is ambiguous. It is refused with a 401 and a warning in the log, and no tenant is picked. `resolvePrincipal` still verifies the signature and `aud` against the chosen IdP, so an unverified `aud` only selects which tenant's IdP does the verifying.
- `IdentityProviderAllowedAudienceRepository.ReplaceForProvider` (called by IdP create and update) refuses an audience that another live IdP with the same issuer already allows, in any tenant. It returns 409. There is no DB constraint, because the issuer lives on the parent row. If a concurrent race gets through, the resolver refuses the pair as ambiguous; this is noted in a `shortcut:` comment.

The request host was not used as an extra filter. Bearer calls reach the API host, which `ResolveTenantHost` does not recognise, so the token's audience (the relying-party client) is what names the tenant.

Tests:
- `tests/integration/repository/federated_issuer_test.go` `TestFederatedIssuer_ResolvedByIssuerAndAudience` (real Postgres): three tenants share one issuer, and the oldest has federation off. Each audience resolves to its own tenant, the disabled IdP is never selected, and a cross-tenant duplicate (issuer, audience) gets 409. It **fails** with the old issuer-only `First()` query.
- `internal/platform/middleware/multi_issuer_cache_test.go` `TestMultiIssuerAuthMiddleware_SharedIssuerResolvesByAudience`: an ambiguous pair gets 401 and no tenant. It **fails** if the single-match rule is removed.
- `internal/idp/repository_provider_allowed_audience_test.go`: the conflict case.

Not done: the resolved tenant's status is not checked before JIT (ticket item 4); that belongs to MTN-003.
