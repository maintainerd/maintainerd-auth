# IAM-015: MRN grants name tenants by their renameable slug, so a rename orphans a tenant's grants and a reused slug inherits them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/service_policy.go` (enforceMRNTenantBoundary, in-flight file), `internal/platform/mrn/mrn.go`, `internal/tenant/service_tenant.go`, `internal/tenant/validation_tenant.go` |
| Standard | plan/09 decision 5 ("Store parsed components as columns; the MRN string is presentation only"); AWS ARN account-ID immutability |

## Summary
The MRN tenant boundary is checked only when a policy is written: the slug in the MRN must resolve to the author's tenant *at that moment*. Policies are stored and evaluated as strings. Tenant slugs can be changed by `UpdateTenant`, and a freed slug can be taken by a new tenant. After tenant `acme` is renamed, its stored grants on `mrn:*:acme:…` stop matching its own resources. If another tenant later registers `acme`, those grants match **that** tenant's resources, which is a cross-tenant grant the write-time check was meant to prevent.

## Evidence
Write-time-only check, by slug. `internal/iam/service_policy.go:824-831`
```go
owner, err := s.tenantDirectory.GetByName(ctx, pattern.Tenant)
if err != nil || owner == nil || owner.TenantID != tenantID {
    return apperror.NewValidation(... "which is not this policy's own tenant")
}
```
Evaluation is string matching (`mrn.go:148-167`). No tenant ID is stored with the policy statement.

Slugs are mutable, and only *current* conflicts are checked. `internal/tenant/service_tenant.go:283-309`
```go
if tenant.Name != name {
    existingTenant, err := txTenantRepo.FindByName(name)
    ...
}
...
tenant.Name = name
```
Update validation allows any valid slug (`validation_tenant.go:84-90`).

## Impact / failure scenario
1. Tenant A (`acme`) holds policies granting its services `mrn:storage:acme::*`.
2. A is renamed `acme-old`, and later a new tenant C is created as `acme`.
3. A's services' PDP decisions now allow C's `mrn:storage:acme::…` resources.

Even without slug reuse, renames silently break every MRN grant of the renamed tenant. Exploitation needs rename plus reuse plus a resource server that uses the PDP, so impact is limited today. It grows once IAM-008 lands.

## Root cause
Policy storage keys on the presentation string rather than on parsed, immutable identifiers, contrary to plan 09 decision 5.

## Recommended fix
- Either make tenant slugs immutable (AWS account IDs are) and tombstone slugs forever, or store MRN components in columns with `tenant_id` (PK/UUID). Evaluate by ID and render the slug for display only.
- On tenant rename, re-validate or rewrite stored MRN statements, and block reuse of slugs that appear in any policy.

## Acceptance criteria
- [ ] A renamed tenant's grants continue to cover only its own resources.
- [ ] A new tenant can never match grants authored by another tenant.

## Tests to add
- Policy service test: create MRN policy, rename tenant, create new tenant with old slug, evaluate → no cross-tenant allow.

## Related
IAM-013, IAM-014, IAM-016. Area 04 (tenant lifecycle).

## Fix 2026-11-28
Commit 2942ae5f. I chose "block reuse and orphaning" over immutable slugs or ID columns. `TenantRepository.PolicyReferencesSlug(slug)` (Postgres regex `mrn:[a-z0-9*-]*:<slug>:` over live `policies.document`) backs two rules. Create and rename refuse a slug any policy names as an MRN tenant segment, so no new tenant inherits another's grants. A tenant whose policies name its own slug cannot be renamed until those policies are updated, so its grants are never orphaned.
- Preserved: renames of tenants with no MRN grants (the TEN rename that moves system clients).
- Tests: `TestTenantService_SlugNamedByPolicies` (3 subtests). They fail with the checks removed (overlay).
- Limit: the check is a text match over JSON. A resource path that itself contains `mrn:x:<slug>:` would also block that slug (false positive, which only refuses).
