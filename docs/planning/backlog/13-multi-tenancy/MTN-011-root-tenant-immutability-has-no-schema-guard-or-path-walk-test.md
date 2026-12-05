# MTN-011: Root-tenant immutability is enforced only by scattered Go checks: the schema lets the root row be renamed, re-flagged, suspended or soft-deleted, and no test walks every mutation path

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `migration/001_create_tenants_table.go`, `migration/050_create_tenant_members_table.go`, `internal/tenant/repository_tenant.go`, `service_tenant.go`, `service_member.go`, `internal/setup`, `tests/integration` |
| Standard | MTN-001 item 4 and acceptance criterion 2, Keycloak (the `master` realm cannot be deleted or renamed) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Every API path checked today refuses to delete, rename, change the status of, or re-own the root tenant. That holds through six separate checks in Go:
- `Update`: name and status.
- `SetStatusByUUID`.
- `DeleteByUUID`, plus a duplicate in the REST handler.
- Member `Create` with role owner.
- Ownership transfer.
- Owner demotion and removal.

The retention purge filters `is_system = false`. Nothing below the service layer holds the invariant:
- The `tenants` row can be updated or soft-deleted by any SQL path.
- `uq_tenants_single_system` ignores soft-deleted rows, so a soft-deleted root permits a second root.
- `tenantRepository.SetSystemStatusByUUID` can flip `is_system` and is dead code.
- No test enumerates every mutation path. MTN-001 acceptance criterion 2 asks for one.

## Evidence
Go checks:
- `service_tenant.go:306-307`: `tenant.IsSystem && (tenant.Name != name || tenant.Status != status)`.
- `:412-413`: `SetStatusByUUID`.
- `:468-470`: `DeleteByUUID`, and the handler duplicate at `handler_tenant.go:631-634`.
- `service_member.go:143-145`: owner `Create`. `:436-438`: transfer.
- `retention.go:64,77`: `is_system = false`.

Schema, `migration/001_create_tenants_table.go:33-37`:
```sql
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenants_name ON tenants (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenants_single_system ON tenants (is_system) WHERE is_system = TRUE AND deleted_at IS NULL;
```
There is no trigger on `tenants`.

Dead flip: `repository_tenant.go:42,132-134` (`SetSystemStatusByUUID`, no caller).

## Impact
No API hole today. The risk is regression:
- A future repository call such as `UpdateByID(map{"status": …})`, a new `Save`, or an admin SQL script can break the setup lock or the root identity without any test failing.
- TEN-004 showed what happens when the root row's status changes: setup reopens.
- A soft-deleted root lets setup create a second root tenant.

## Root cause
The invariant is a rule each service method repeats, not a property of the row.

## Recommended fix
1. **Schema (new migration).** A `BEFORE UPDATE OR DELETE` trigger on `tenants`:
   - When `OLD.is_system`, refuse any change to `name`, `tenant_uuid`, `is_system`, `status` (except setup's single `pending → active`) and `deleted_at`, and refuse DELETE.
   - Refuse `NEW.is_system = TRUE` on UPDATE.
   - Use the same transaction-local GUC style as the audit tables (DAT-006) for setup's one allowed transition, e.g. `maintainerd.allow_root_activation = 'setup'`.
   - Make `uq_tenants_single_system` unconditional (`WHERE is_system`).
2. **Root owner.** Add a trigger (or extend the existing owner index logic) refusing UPDATE/DELETE of the root tenant's `owner` row in `tenant_members`, so the root cannot be re-owned below the API.
3. Delete `SetSystemStatusByUUID` from the interface and the repository.
4. Keep the Go checks (they give clean 4xx messages). Collapse the handler duplicate in `Delete` into the service check.
5. **Path-walk test (real Postgres).** Enumerate every REST route in `tenant/routes.go` and every `TenantService`/`TenantSettingService` RPC, plus setup's RPCs after lock. Call each mutating one on the root tenant as the root owner with step-up (the strongest caller). Assert a 4xx and that the root row and owner membership are byte-identical afterwards. The test fails when a new mutating route is added without a case.

Preserves: setup's `pending → active` transition (TEN-004), display name and description edits on the root, and the regular-tenant lifecycle.

## Acceptance criteria
- [ ] `UPDATE tenants SET name='x' WHERE is_system` and `UPDATE … SET deleted_at = now()` fail in Postgres.
- [ ] A second `is_system` row cannot exist even if the first is soft-deleted.
- [ ] The path-walk test covers every tenant mutation route and RPC, and passes.
- [ ] `SetSystemStatusByUUID` is gone.

## Tests to add
- `migcheck` real-DB test for the trigger (allowed: display name, description, setup activation under the GUC; refused: everything else).
- `tests/integration/tenant_root_immutability_test.go` (path walk).

## Related
TEN-004, DAT-006 (GUC pattern), MTN-001 acceptance criterion 2, MTN-005 (integration harness), MTN-009.

## Fix 2026-12-03
**Schema (`migration/001_create_tenants_table.go`, edited in place).**
- New trigger `trg_tenants_protect_system` (function `protect_system_tenant`), `BEFORE UPDATE OR DELETE` on `tenants`. On the root row it refuses:
  - any change to `tenant_id`, `tenant_uuid`, `name` or `is_system`;
  - setting `deleted_at`;
  - `DELETE`;
  - any status change except `pending → active`.
- It also refuses flagging any other row `is_system`.
- `uq_tenants_single_system` is now `WHERE is_system`. A soft-deleted root still counts, so a second root can never exist.
- Setup activates the root with a GORM `Save` in `CreateAdmin` and `CompleteSetup`. Nothing can move the root back to `pending`, so the one allowed transition can happen only once.
- No GUC was added (the ticket suggested one). Any SQL session can set a GUC, so it would add nothing over allowing exactly that transition.

**Go.**
- The five service checks now go through one helper, `refuseSystemTenantChange` (`service_tenant.go`). They are:
  - `Update`
  - `SetStatusByUUID`
  - `DeleteByUUID`
  - owner `Create`
  - ownership transfer
- The duplicate check in the REST `Delete` handler is gone. Deleting the root over REST now answers 400 (was 403), the same as gRPC `DeleteTenant`.
- `TenantRepository.SetSystemStatusByUUID` is deleted, with its mocks and test.

**Behaviour preserved:**
- Setup's `pending → active`.
- Display name, description and metadata edits on the root.
- The full lifecycle of regular tenants.
- Every existing guard message still names "system tenant".

**Tests:**
- `internal/platform/runner/migcheck_root_tenant_test.go` `TestRootTenantIsImmutableInTheSchema` runs raw SQL on Postgres 17 through `MIGCHECK_DSN`. Without the fix it fails with 12 accepted writes.
- `tests/integration/tenant_root_immutability_test.go` `TestRootTenant_EveryMutationPathRefusesIt`:
  - It enumerates the mutating tenant, tenant-settings and setup routes (`chi.Walk`) and the mutating TenantService, TenantSettingService and SetupService RPCs. It fails if any of them has no case.
  - It calls each one on the root as the root owner. REST calls use step-up. gRPC calls go straight to the handler, skipping the interceptors.
  - It asserts that the root row, the number of roots and the owner membership are unchanged.
  - Its schema subtest fails without the trigger.
- `handler_tenant_test.go` Delete cases updated.

**DB ALTER for an existing dev DB:**
```sql
DROP INDEX IF EXISTS uq_tenants_single_system;
CREATE UNIQUE INDEX uq_tenants_single_system ON tenants (is_system) WHERE is_system;
```
Then run the `CREATE OR REPLACE FUNCTION protect_system_tenant…` and `CREATE TRIGGER trg_tenants_protect_system…` statements from 001.

**Open:**
- Nothing in the schema stops SQL from re-owning the root through `tenant_members`. The Go guards and the walk cover the API. A trigger there would also block cascades that delete users.
- The trigger does not cover `TRUNCATE`.
- For rate-limit and audit, the settings returned by GET fail validation when PUT back (`exempt_ips` / `event_types must be a list of strings`). This is a separate small bug.
- The harness root is named `system`, which is a reserved slug. Any root update that keeps that name fails DTO validation, so display-name edits are unreachable over the API on such an install (see TEN-020).
