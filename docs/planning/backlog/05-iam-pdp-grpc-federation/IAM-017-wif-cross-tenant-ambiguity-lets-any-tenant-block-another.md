# IAM-017: Any tenant can block another tenant's workload-identity exchanges by registering an overlapping federation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/federation/service_workload_exchange.go` (matchFederation), `internal/federation/repository_workload_identity_federation.go` (FindActiveByIssuer), `internal/federation/validation_workload_identity_federation.go` |
| Standard | OWASP ASVS 4.0.3 V11.1.x (business-logic abuse); RFC 8693 §2 |

## Summary
The keyless exchange carries no tenant signal. It loads every active federation for the issuer **across all tenants**, and if matches come from more than one tenant it refuses the exchange (fail-closed). That stops mis-binding. But it means a tenant can register `issuer = token.actions.githubusercontent.com`, `audience = <victim's audience>` and `subject_pattern = "repo:victim-org/*"`. Nothing verifies that the registering tenant owns that org, repo or namespace. From then on every exchange by the victim's workloads fails with "matches workload identity federations in more than one tenant".

## Evidence
`internal/federation/service_workload_exchange.go:137, 180-187`
```go
feds, err := s.repo.FindActiveByIssuer(issuer)
...
fed, matchErr := s.matchFederation(feds, claims)
```
`:356-361`
```go
if len(tenants) > 1 {
    return nil, apperror.NewOAuthInvalidGrant(
        "this token matches workload identity federations in more than one tenant; " + ...)
}
```
Validation only checks breadth (`SubjectPatternTooBroad`, `validation_workload_identity_federation.go:98-119`), not ownership. Audience strings are visible in any subject token the victim's workloads present, and are often guessable.

## Impact / failure scenario
A cross-tenant denial of service against keyless CI/CD and Kubernetes authentication: deploy pipelines and pods of the victim tenant can no longer obtain tokens. The victim cannot remove the other tenant's rule.

## Root cause
Tenant resolution depends on global uniqueness of `(issuer, audience, subject)` that nobody enforces at write time.

## Recommended fix
- Add a tenant signal to the exchange: a tenant-scoped token endpoint host (`{tenant}.identity…`), or a required `client_id` (public, not a secret) naming the target client. Then match only that tenant's federations.
- Optionally enforce uniqueness of `(issuer, audience)` across tenants at write time, or require a per-tenant unique audience (for example include the tenant UUID), so overlaps cannot be created.

## Acceptance criteria
- [ ] A federation created in tenant B cannot change the outcome of an exchange intended for tenant A.
- [ ] Exchanges remain unambiguous without relying on row order.

## Tests to add
- `security_workload_exchange_test.go`: two tenants register overlapping patterns. The exchange addressed to tenant A (by host or client_id) succeeds, and B's rule is ignored.

## Related
IAM-004, IAM-018, IAM-020. Area 02 (token endpoint routing).

## Fix 2026-11-28
Commit 96171092. The keyless token exchange now reads an optional public `client_id`. When present, only the federations mapped to that client (and so its tenant) are considered, and another tenant's overlapping rule cannot change the outcome. Without it, the fail-closed cross-tenant ambiguity rule stands. Plumbed through `oauth.WorkloadTokenExchangeInput.ClientID` → `federation.WorkloadExchangeInput.ClientID`.
- Test: `TestExchangeWorkloadToken_ClientIDSelectsTheTenant`. The client_id case fails without the filter (overlay).
- Not done: write-time uniqueness of `(issuer, audience)` across tenants. Workloads that send no `client_id` can still be blocked; docs should tell WIF callers to send it.
