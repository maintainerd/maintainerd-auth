# DAT-006: The tenant retention purge can never delete a tenant that has policy history or token-exchange rows, and one such tenant blocks the purge of every other tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Data integrity (compliance) |
| Severity | High |
| Confidence | Confirmed (traced in code: the trigger functions raise unconditionally on DELETE; the purge is one DELETE statement in one transaction) |
| Mode | Both |
| Component | `internal/tenant/retention.go`; `policy_version_history` (migration 010), `oauth_token_exchanges` (migration 071) |

## Summary
Soft-deleted tenants are hard-deleted after 30 days so their PII cascades away. The purge sets the two "sanctioned delete" GUCs for `auth_events` and `management_audit_log`. Two other append-only tables have their own immutability triggers, and these raise on *any* DELETE with no GUC exemption. Both are `ON DELETE CASCADE` from `tenants`. So the cascade raises, and the single `DELETE FROM tenants WHERE … < cutoff` statement rolls back for all expired tenants together. `policy_version_history` gets a row on every policy update, so this triggers for ordinary tenants.

## Evidence
`internal/tenant/retention.go:56-66`:
```go
if err := tx.Exec("SELECT set_config('maintainerd.allow_auth_event_delete', 'tenant_delete', true)").Error; ...
if err := tx.Exec("SELECT set_config('maintainerd.allow_management_audit_log_delete', 'tenant_delete', true)").Error; ...
result := tx.Unscoped().
    Where("deleted_at IS NOT NULL AND deleted_at < ? AND is_system = false", cutoff).
    Delete(&Tenant{})
```
`010_create_policy_version_history_table.go:10-11, 25-34`:
```sql
tenant_id BIGINT NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
policy_id BIGINT NOT NULL REFERENCES policies(policy_id) ON DELETE RESTRICT,
...
RAISE EXCEPTION 'policy_version_history rows are immutable';
... BEFORE UPDATE OR DELETE ON policy_version_history
```
`071_create_oauth_token_exchanges_table.go:10-11, 30-39`: `tenant_id … ON DELETE CASCADE`, `actor_client_id … ON DELETE CASCADE`, and a trigger that raises on every `UPDATE OR DELETE`.
Writers exist: `iam/service_policy.go:485` (every policy update) and `oauth/service_token_exchange.go:262`, `app/adapters_federation.go:31`.
`internal/tenant/retention_test.go:29-40` uses sqlmock, so no trigger runs.

## Impact / failure scenario
A tenant that ever edited a policy is soft-deleted. Thirty days later the daily purge fails with "policy_version_history rows are immutable", logs an error, and commits nothing. Every other expired tenant also stays forever, along with its users' PII. That breaks the GDPR/retention promise the code comment describes. The same triggers also make the `ON DELETE SET NULL` FKs on `oauth_token_exchanges.subject_user_id/subject_client_id` unusable if those parents are ever hard-deleted.

## Recommended fix
1. Give both trigger functions the same sanctioned-delete GUC exemption as `auth_events` (`maintainerd.allow_*_delete IN ('retention','tenant_delete')`), and set it in `runTenantRetention`.
2. Change `policy_version_history.policy_id` to `ON DELETE CASCADE`. Policies are only ever soft-deleted in normal use, so `RESTRICT` only bites during a purge.
3. Purge one tenant per transaction (loop over IDs, `LIMIT` a batch), so one bad tenant cannot block the rest, and report the failing tenant ID.
4. Keep one registry of "append-only tables + GUC name" and have a test assert that every trigger function honours it.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | `prevent_policy_version_history_mutation()` — add a GUC exemption (migration 010) | ⬜ Todo |
| 2 | `prevent_oauth_token_exchanges_mutation()` — add a GUC exemption (migration 071) | ⬜ Todo |
| 3 | `policy_version_history.policy_id` `RESTRICT` → `CASCADE` | ⬜ Todo |
| 4 | `runTenantRetention` sets every GUC and purges per tenant | ⬜ Todo |
| 5 | `auth_events` and `management_audit_log` exemptions already exist and are set | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Soft-delete a tenant with policy history, token exchanges, auth events and audit rows; run the purge → tenant and all children gone | integration | ⬜ Todo |
| 2 | Two expired tenants, one failing → the other is still purged | integration | ⬜ Todo |
| 3 | Direct DELETE on both tables without the GUC still raises | integration | ⬜ Todo |

## Related
DAT-010 (unbounded growth of append-only tables), PLT-009, IDP-019 (GDPR erasure leaves personal data behind), TST-011.

## Re-audit 2026-11-28
Still valid; code unchanged (`internal/tenant/retention.go:56-71`, migrations 010 and 071). One more blocker the fix must cover (Confidence: Likely — reasoned from DDL, no database was available to run the cascade):
- `auth_events.actor_user_id` / `target_user_id` (`060_create_auth_events_table.go`) and `management_audit_log.actor_user_id` (`057_create_management_audit_log_table.go`) are `ON DELETE SET NULL` to `users`. The tenant purge cascades `tenants → users`, and that cascade turns into an UPDATE on the audit rows. Both immutability triggers raise on every UPDATE; the `tenant_delete` GUC only exempts DELETE. Whether the user cascade or the direct `tenant_id` cascade runs first depends on Postgres RI trigger order, so this can still block a purge after items 1-2 are fixed.
- Fix addition: let the two audit triggers also accept the FK-driven `UPDATE` under the same GUC, or delete the tenant's audit rows explicitly (under the GUC) before deleting the tenant row. The DB-tier test must include a tenant whose users have auth events.

## Fix 2026-11-28
- Migrations 010 and 071: the immutability triggers allow the change when the transaction-local GUC (`maintainerd.allow_policy_version_history_delete` / `maintainerd.allow_oauth_token_exchange_delete`) is `tenant_delete`. Otherwise they still raise.
- Migration 010: `policy_version_history.policy_id` is `ON DELETE CASCADE` (now composite with tenant_id, DAT-001).
- Migrations 057 and 060 (re-audit): under `tenant_delete` the audit triggers also accept the UPDATE that an actor/target `ON DELETE SET NULL` cascade runs. Today's cascade order deleted the audit rows first, so the test passes without it, but that order is not guaranteed.
- `tenant/retention.go`: one transaction per expired tenant, all four GUCs set from one list (`purgeGUCs`), and a failing tenant is logged by ID and skipped.

Tests: `TestTenantRetention_PurgesTenantWithHistory_RealDB` (real DB) seeds two expired tenants with policy history, token exchanges, auth events and audit rows. It asserts both are purged, a live tenant survives, and direct DELETE/UPDATE on the four tables still fail without the flag. It failed before ("policy_version_history rows are immutable"). `TestTenantRetentionRunner` (sqlmock) covers "one tenant fails, the next is still purged". Real-DB checks are opt-in: `MIGCHECK_DSN=<throwaway db> go test ./internal/platform/runner/ ./internal/tenant/` (they skip without it, like the existing `TestMigrationsApplyToFreshDatabase`). Unit tests use sqlmock and cannot see a schema change.

Existing dev DB: recreate it.
