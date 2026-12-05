# IDP-025: Admin "link identity" (`POST /users/{uuid}/identities`) can never succeed — it writes `provisioning_source='admin_link'`, which the table's CHECK constraint rejects

> 🔁 **Duplicate of [DAT-002](../09-data-models-performance/DAT-002-code-writes-status-values-the-check-constraints-reject.md)** (lead review 2026-10-15). Fix and track on DAT-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [DAT-002](../09-data-models-performance/DAT-002-code-writes-status-values-the-check-constraints-reject.md) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code; needs a real Postgres to observe — unit tests use sqlmock and a mocked repository, which do not enforce CHECK constraints) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`AdminLinkIdentity`), `internal/platform/database/migration/030_create_user_identities_table.go` |
| Standard | — |

## Summary
`AdminLinkIdentity` is the operator remedy for a user who ended up with a duplicate account after signing in through a new IdP. It inserts the new `user_identities` row with `provisioning_source = 'admin_link'`, but migration 030 constrains that column to `'jit','scim','manual','invite','import'`. Every call therefore fails at insert time with a constraint violation, surfaced as a 500 "failed to link identity". The unit tests pass only because they mock the repository and the database.

## Evidence
`internal/user/service_user.go:2114-2125`
```go
identity := &UserIdentity{
	TenantID:           tenantID,
	UserID:             user.UserID,
	IdentityProviderID: provider.IdentityProviderID,
	Provider:           provider.Provider,
	Sub:                sub,
	Metadata:           datatypes.JSON([]byte("{}")),
	ProvisioningSource: ptr.Ptr("admin_link"),
}
created, err := s.userIdentityRepo.Create(identity)
if err != nil { ... return nil, apperror.NewInternal("failed to link identity", err) }
```
`internal/platform/database/migration/030_create_user_identities_table.go:24-29`
```sql
provisioning_source   VARCHAR(50)
    CONSTRAINT chk_user_identities_provisioning_source CHECK (
        provisioning_source IS NULL OR provisioning_source IN (
            'jit', 'scim', 'manual', 'invite', 'import'
        )
    ),
```
`internal/user/service_user_admin_test.go:203-330` — tests use `sqlmock` rows and the mock `userIdentityRepo`, so the constraint is never exercised.

## Impact / failure scenario
The only admin path to merge a duplicate federated account is dead; operators get a 500 and an "internal error" audit trail. Users who lost access to their original account cannot be helped without direct DB edits.

## Root cause
New enum value introduced in code without updating the CHECK list; no integration test covers the endpoint.

## Recommended fix
Use the existing `'manual'` value (semantically "admin-created"), or add `'admin_link'` to the CHECK list by editing migration 030 in place (repo rule: create-only migrations pre-release). Map constraint violations (`gorm.ErrCheckConstraintViolated`) to a 400/500 with a clear message rather than a generic internal error.

## Acceptance criteria
- [ ] `POST /users/{uuid}/identities` with a valid active provider and unused `sub` returns 200 and the row exists in Postgres.
- [ ] The value written is permitted by the CHECK constraint.

## Tests to add
- Integration test (`tests/integration`, tag `integration`) for `AdminLinkIdentity` against Postgres.
- Unit test asserting the `ProvisioningSource` value is one of the allowed constants (shared constant list used by both migration and code).

## Related
- 🔁 Duplicate of DAT-002 (area 09), which lists this and four other code-vs-CHECK mismatches (incl. `status='deleted'` on self-service delete, IDP-020).
- IDP-001 (identity keying — `AdminLinkIdentity` already checks `(tenant_id, sub)` correctly).
