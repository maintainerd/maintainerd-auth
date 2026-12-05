# DAT-003: Deleting any OAuth client fails with a 500 — the child cleanup filters `client_permissions` on a `client_id` column that table does not have

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; SQL rendered with GORM DryRun against the repo's pinned gorm v1.31.2 + postgres driver v1.6.2) |
| Mode | Both |
| Component | `internal/client/service_client.go` (`DeleteByUUID`), `internal/client/model_client_permission.go`, `client_permissions` (migration 022) |

## Summary
`DeleteByUUID` clears the client's children in a loop with the same `WHERE client_id = ?` for every model. `client_permissions` has no `client_id` column; it hangs off `client_apis` through `client_api_id`. PostgreSQL rejects the statement (42703, undefined column), the transaction rolls back, and no client can ever be deleted. The unit test passes because its sqlmock pattern matches only `DELETE FROM "client_permissions"` and ignores the WHERE clause.

## Evidence
`internal/client/service_client.go:1428-1438`:
```go
for _, child := range []any{
    &ClientURI{},
    &ClientIdentityProvider{},
    &ClientPermission{},
    &ClientAPI{},
    &ClientRole{},
} {
    if err := tx.Where("client_id = ?", Client.ClientID).Delete(child).Error; err != nil {
        return err
    }
}
```
`internal/client/model_client_permission.go:10-15`: the fields are `client_permission_id, client_permission_uuid, client_api_id, permission_id, created_at` — there is no `ClientID`.
`022_create_client_permissions_table.go:10-16`: same columns, no `client_id`.
GORM DryRun output for that line: `DELETE FROM "client_permissions" WHERE client_id = 7`.
`internal/client/service_client_test.go:884`: `mock.ExpectExec(\`DELETE FROM "client_permissions"\`)`.

## Impact / failure scenario
An admin deletes a compromised or retired client through the console or gRPC. The call returns 500 and the client stays active, still able to authenticate and mint tokens. Because the failure is inside the transaction, the earlier soft deletes of URIs and connections are rolled back too, so nothing changes at all.

## Recommended fix
Delete permissions through their parent:
```go
tx.Where("client_api_id IN (?)", tx.Model(&ClientAPI{}).Select("client_api_id").Where("client_id = ?", id)).Delete(&ClientPermission{})
```
Run it before the `ClientAPI` delete. Better still, drop the generic loop and give each child an explicit, typed delete in its repository. Tighten the test to assert the full SQL, including the WHERE column.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | Fix the `client_permissions` predicate in `service_client.go:1435` | ⬜ Todo |
| 2 | Make the sqlmock expectation in `service_client_test.go:884-886` match the WHERE clause | ⬜ Todo |
| 3 | Audit every other generic `Where("<col> = ?").Delete(m)` loop (`tenant/repository_tenant.go:122-126` checked: every model there has `tenant_id`) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Delete a client that has APIs, permissions, roles, URIs and connections → 200; children removed or soft-deleted | integration | ⬜ Todo |
| 2 | Unit test asserting the exact DELETE statement for each child | unit | ⬜ Todo |

## Related
TST-011 (the integration tier is sqlmock only), DAT-002 (same "only real Postgres catches it" class).

## Fix 2026-11-28
`DeleteByUUID` clears `client_permissions` through its parent with `DELETE FROM client_permissions WHERE client_api_id IN (SELECT client_api_id FROM client_apis WHERE client_id = ?)`, before `client_apis` goes, and the generic loop no longer includes `ClientPermission`. Everything else in the delete is unchanged.

Test: `TestClientService_DeleteByUUID/success` now asserts the full statement and WHERE column of each hard delete. It failed against the old code. `./internal/client` passes.
