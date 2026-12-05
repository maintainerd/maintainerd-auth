# MTN-002: Every tenant shares one issuer and key set, and API audiences are unique only per tenant, so a tenant admin can mint access credentials that another tenant's resource server accepts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code and docs) |
| Mode | Both |
| Component | `internal/platform/jwt/issuer.go`, `internal/iam/service_api.go`, `internal/iam/validation_api.go`, `migration/011_create_apis_table.go`, `internal/oauth/api_audience.go`, OIDC discovery, `docs/integration.md`, `maintainerd-sdk` verifier |
| Standard | RFC 9068 §4 (iss + aud validation), RFC 8707, OWASP ASVS V3.5 (token audience), Keycloak per-realm issuer, Cognito per-pool issuer |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
All tenants share one `iss` (`APP_PUBLIC_HOSTNAME`) and one signing-key set. The integration guide tells resource servers that `aud` is what isolates them. But an API's `identifier`, which becomes `aud`, is unique only within a tenant, and admins choose it freely as any `https://` URI or `urn:`. An admin of tenant A can register an API whose identifier equals tenant B's API identifier, link a machine client to it, and get a `client_credentials` credential with `iss` = the shared issuer, `aud` = B's API, and a valid signature. B's resource server checks `iss`, `aud` and the signature, as the docs and the Go SDK verifier do, and accepts it. The only thing that differs is the `tenant_id` claim, which the docs do not tell resource servers to check.

## Evidence
One issuer for every tenant, `internal/platform/jwt/issuer.go:24-29`:
```go
func TokenIssuer(clientDomain string) string {
	if issuer := strings.TrimSpace(config.AppPublicHostname); issuer != "" {
		return issuer
	}
```
Commit `5558ce52`: "one shared signing-key set and issuer … Tenant isolation does not come from `iss` … but from the `client_id` and `tenant_id` claims".

API identifiers are unique per tenant only:
- `migration/011_create_apis_table.go:66`: `CREATE UNIQUE INDEX … uq_apis_tenant_identifier ON apis (tenant_id, identifier)`.
- `internal/iam/service_api.go:208-222`: a caller-supplied identifier is checked only by `FindByIdentifier(identifier, tenantID)`.
- `internal/iam/validation_api.go:41-51` accepts any absolute `https://` URI or `urn:`.

Audience resolution stays inside the client's own tenant (`internal/oauth/api_audience.go:75,104`), so tenant A's client can request A's copy of the identifier.

`docs/integration.md:89`: "`aud` | your API identifier. **Required**: every tenant's tokens share one issuer and one key set, so `aud` is what isolates you". `:124` documents the SDK verifier as checking iss, aud, token_type, alg and DPoP. It does not check `tenant_id`.

## Impact
Tenant B protects `https://api.b.example` with maintainerd. An admin of tenant A (or anyone holding `api:create` + `client:create` in any tenant, including a self-service trial tenant) does three things:
1. Creates an API with identifier `https://api.b.example` and the permissions B's API checks (permission names are free text).
2. Links a machine client to it.
3. Calls `client_credentials&audience=https://api.b.example`.

The resulting credential passes B's verifier with any permissions A chose, so this is full cross-tenant authorization bypass at every resource server that follows the docs. User-delegated access credentials work the same way.

Keycloak (`/realms/{realm}`) and Cognito (`/{userPoolId}`) put the tenant in `iss`, so a standard verifier rejects this.

## Root cause
The tenant boundary for resource servers rests on `aud`, but `aud` values are namespaced per tenant while `iss` and the keys are global.

## Recommended fix
1. **Per-tenant issuer (Keycloak/Cognito parity).** `iss = <APP_PUBLIC_HOSTNAME>/t/<tenant_uuid>` (or `/t/<slug>` if renames stay restricted; the UUID is preferred because it is immutable).
   - Serve discovery per tenant at `/t/<id>/.well-known/openid-configuration`. Keys may stay shared at first, so `jwks_uri` can point to the same JWKS.
   - `validateIssuerClaim` accepts the issuer of the token's own tenant, cross-checked against `tenant_id`.
   - The root tenant keeps the bare issuer for backward compatibility.
   - Existing clients and SDKs configure the issuer by URL, so regular tenants' relying parties must switch to the per-tenant issuer. Document a migration window in which both are accepted for verification only.
2. **Immediate mitigation (independent, small).** Make custom API identifiers globally unique: `uq_apis_identifier ON apis (identifier) WHERE deleted_at IS NULL`, and change the duplicate check in `service_api.go` to global. Keep generated `urn:maintainerd:api:<random>` as the default.
   - Squatting a known identifier then blocks the victim's registration instead of forging access. This is acceptable, because a squat is visible as a 409.
3. Update `docs/integration.md` and the SDK verifier to also require `tenant_id` equal to the configured tenant until step 1 ships.

Preserves: one key set and its rotation (TOK-003), the root tenant's issuer, and generated URN identifiers.

## Acceptance criteria
- [ ] Two tenants cannot hold the same live custom API identifier (DB-enforced).
- [ ] An access credential minted for tenant A fails the SDK verifier configured for tenant B, even when the `aud` strings match.
- [ ] Discovery for a regular tenant advertises its own issuer. Tokens carry it, and the server rejects a token whose `iss` does not belong to its `tenant_id`.

## Tests to add
- Real-Postgres: creating an API in tenant B with an identifier live in tenant A returns 409.
- `jwt`: `validateIssuerClaim` refuses tenant A's issuer on a credential whose `tenant_id` is B.
- SDK verifier: a credential with a matching `aud` and another tenant's `iss` is rejected.

## Related
TOK-003, TOK-013 (issuer allow-list), ECO-017 (URN identifiers), MTN-005 (R1: the credential's tenant must equal its claims), TARGET-MODEL.md §2.8.

## Fix 2026-12-03
The single issuer stays, as the owner decided. The fix is the ticket's "immediate mitigation", plus `tenant_id` made part of the resource-server contract.

- **Schema.** `migration/011_create_apis_table.go`: `uq_apis_tenant_identifier ON apis (tenant_id, identifier)` is replaced by `uq_apis_identifier ON apis (identifier) WHERE deleted_at IS NULL`. Two tenants can no longer hold the same live API identifier (`aud`).
- **Service.** `APIRepository.FindByIdentifier(identifier)` is now global (the tenant argument is gone). `APIService.Create` refuses an identifier that is live in any tenant with a 409: "an api with this identifier already exists; api identifiers are unique across all tenants". `Update` cannot change the identifier, so create is the only write path. Setup's `EnsureResourceAPI` uses the global finder too. Its existing `ServiceID` check also refuses another tenant's row, because service ids are global.
- **Docs.** In `docs/integration.md` §5, `tenant_id` is now a **required** check next to `aud`. §8 tells SDK users to check `tenant_id` in their own middleware if their SDK does not.

Preserved: generated `urn:maintainerd:api:<random>` identifiers, the shared key set and its rotation, the root issuer, and the per-tenant audience rule in `oauth/api_audience.go`. Only its comments were updated.

Tests:
- `tests/integration/repository/api_identifier_test.go` `TestAPIIdentifier_UniqueAcrossTenants` (real Postgres): when tenant B uses tenant A's identifier, the service returns 409 and a raw INSERT gets a unique violation. A soft-deleted identifier is free again. It **fails without the fix** (the service accepts the squat).
- `internal/iam/service_api_test.go`: the duplicate case now uses another tenant's row.

DB: an existing dev DB needs `DROP INDEX uq_apis_tenant_identifier; CREATE UNIQUE INDEX uq_apis_identifier ON apis (identifier) WHERE deleted_at IS NULL;`. Resolve any cross-tenant duplicates first.

**Lead 2026-12-03:** the SDK side is done. Go SDK d8f70fe (`Verifier.ExpectedTenant`) and JS SDK ff69dfa (`expectedTenant`) reject tokens of any other tenant. A per-tenant issuer stays declined by owner decision (one issuer, like a single Auth0 domain), so nothing is left.
