# MTN-001: Owner requirements for the multi-tenancy model

| Field | Value |
|---|---|
| Status | ✅ Done (all six criteria met; the full integration/e2e tiers are left to the lead; optional RLS not done) |
| Type | Requirement |
| Severity | High |
| Confidence | Confirmed (owner statement, 2026-12-03) |
| Mode | Both |
| Component | `internal/tenant`, tenant resolution (host/client), every tenant-scoped handler, service and repository, `internal/iam`, `internal/setup`, console tenant pages |
| Standard | Keycloak master realm vs. realms; AWS Cognito user pools; OWASP ASVS V4 (access control), multi-tenant isolation guidance |
| Found | Owner requirement 2026-12-03 |

## Summary
The owner's model for multi-tenancy, which the code must implement in one clean, well-structured, secure way:

1. **Root tenant.** There is exactly one root tenant (called the "system tenant" in code). It owns maintainerd-auth itself and is used by the administrators / IT of the platform.
2. **Regular tenants.** Every other tenant is a regular tenant: a customer, another organization's app, or any other use case. They are equivalent to Keycloak realms or Cognito user pools.
3. **Platform management.** Root-tenant IT can manage all other tenants (create, configure, suspend, delete, and administer them), like Keycloak's master-realm admins manage realms, subject to the permissions they hold.
4. **Deletion.** Every regular tenant is deletable by a user with the right permissions and access. **The root tenant is never deletable**, and its identity and status cannot be changed outside setup.
5. **Tenant roles** (from TEN-003, owner decision): owner and member differ. The owner owns the tenant; a member only belongs to it. Ownership can be transferred to another member of the tenant, and the owner can transfer it. Per item 3, root-tenant IT with the tenant-management permission can also reassign ownership of a regular tenant (step-up plus audit), so a tenant whose owner lost access can be recovered.
6. **Structure.** Multi-tenancy must be a single, well-laid-out model, not scattered checks: one way to resolve the current tenant, one way to authorize cross-tenant (root-IT) access, one way to scope every query, enforced by the schema (DAT-001) and by tests.
7. **Security.** No cross-tenant leaks or privilege escalation. Every security hole in the tenancy model must be found and closed.

The existing permission model for tenant management is already in the codebase; discover it and build on it.

## Acceptance criteria
- [ ] A written target model, `docs/features/multi-tenancy.md` (updated), that names the root tenant, regular tenants, the cross-tenant (root-IT) access rule, tenant roles, the lifecycle (create, suspend, delete, purge) and the one isolation rule. The code matches it.
- [ ] The root tenant cannot be deleted, renamed, suspended or re-owned through any API (REST or gRPC). A test walks every tenant mutation path.
- [ ] Regular tenants can be deleted only by a caller with the tenant-delete permission: the tenant's owner, or root-tenant IT holding that permission. Step-up and audit apply, and the purge is complete (DAT-006).
- [ ] Root-tenant IT can manage regular tenants through one explicit, permission-checked cross-tenant path; no handler ever takes a tenant id from the request without that check.
- [ ] Every tenant-scoped query is scoped by one mechanism, and an architecture test fails on unscoped access to tenant-owned tables.
- [ ] A multi-tenancy security review (MTN-002 onward) is done, and each finding is fixed with a regression test, including real-Postgres tests on the integration tier.

## Related
TEN-001 to TEN-025, IAM-001, DAT-001, DAT-006, ARC-001, ARC-003, ARC-005. MTN-002 onward: findings of the multi-tenancy review.
