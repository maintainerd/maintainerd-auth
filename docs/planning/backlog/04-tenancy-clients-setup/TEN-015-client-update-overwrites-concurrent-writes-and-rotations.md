# TEN-015: Client update reads and then rewrites the whole client row, so a concurrent change, including a credential rotation, can be silently lost, and the `expected_updated_at` check runs before the write instead of with it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code); the race needs concurrent requests (Likely at runtime: run `RotateSecret` while a slow `Update` holds its transaction, then check that `secret_hash` reverted) |
| Mode | Both |
| Component | `internal/client/service_client.go` (`Update`, `SetStatusByUUID`, `RotateSecret`, `assertClientUnchangedSince`), `internal/platform/database/base_repository.go` (`CreateOrUpdate`) |
| Standard | CWE-362 / CWE-367 (TOCTOU) |

## Summary
`Update` loads the client with a plain `SELECT` (no row lock). It compares `updated_at` with the caller's `expected_updated_at` in Go, then saves the whole struct with GORM `Save`, which writes every column. Two problems follow:
- The optimistic-concurrency check is check-then-act. Two editors who loaded the same version both pass it, and the later write wins silently.
- Because `Save` rewrites all columns, an `Update` that started before a concurrent `RotateSecret` and commits after it writes the old `secret_hash`/`previous_secret_*` back. The rotation is undone while the rotation API has already returned the new secret and audited "secret rotated".

gRPC `UpdateClient` never sends the concurrency token at all.

## Evidence
`internal/client/service_client.go:1103-1114` — unlocked read, then a Go-side compare:
```go
Client, err := txClientRepo.FindByUUIDAndTenantID(ClientUUID, tenantID)
...
if err := assertClientUnchangedSince(Client, expectedUpdatedAt); err != nil {
```
`service_client.go:1250` — `txClientRepo.CreateOrUpdate(Client)`, which is `r.db.Omit(clause.Associations).Save(entity)` (`base_repository.go:120-125`), a full-row UPDATE including `secret_hash`, `secret_encrypted`, `previous_secret_*`, `status`.

`service_client.go:1005-1008` — `RotateSecret` changes those same columns through the same full-row `Save`.

`service_client.go:2633-2644` — `assertClientUnchangedSince` returns nil when no token is supplied. `internal/client/handler_client_grpc.go:250` passes `nil` for every gRPC update. `FindByUUIDAndTenantID` (`repository_client.go:83-101`) has no `FOR UPDATE`.

## Impact / failure scenario
- An admin rotates a leaked client secret while another admin (or core over gRPC) saves an unrelated edit to the same client. The leaked secret is reinstated, with no error and with an audit trail that says it was rotated.
- Two console editors overwrite each other despite the feature that was meant to prevent it.

## Root cause
Read-modify-write of the whole aggregate without a row lock or a conditional `UPDATE … WHERE updated_at = ?`. The same full-row `Save` is used for narrow mutations such as status changes and credential rotation.

## Recommended fix
- Load with `clause.Locking{Strength: "UPDATE"}` inside the transaction in `Update`, `SetStatusByUUID`, `RotateSecret` and the URI mutations, or
- Make the concurrency check part of the write: `UPDATE clients SET … WHERE client_id = ? AND updated_at = ?`, treating 0 rows as a conflict.
- Make narrow mutations narrow: `RotateSecret` and `SetStatus` should `Updates(map{…})` only their columns, and `Update` should never write credential columns.
- Require `expected_updated_at` on gRPC `UpdateClient` too, or document it as last-writer-wins.

## Acceptance criteria
- [ ] Concurrent `Update` + `RotateSecret` never reverts `secret_hash`.
- [ ] Two updates with the same `expected_updated_at` → exactly one succeeds and the other gets 409.
- [ ] `Update` SQL does not include credential columns.

## Tests to add
- Integration test (two transactions) for the rotation-revert race.
- sqlmock test asserting `RotateSecret`/`SetStatus` issue column-scoped updates.
- Test that `Update` with a stale token returns 409 even when the stale read happened inside the same transaction window.

## Related
TEN-006 (system-client guards also live in these functions).

## Fix 2026-11-28
Commit 2046fa0d. New `ClientRepository.FindByUUIDAndTenantIDForUpdate` (`SELECT … FOR UPDATE OF "clients"`). `Update`, `RotateSecret` and `SetStatusByUUID` now load the client through it, inside their transactions. Concurrent writers to one client therefore serialize: two editors can no longer both pass the `expected_updated_at` check, and an `Update` whose whole-row Save would have written back a secret replaced by a concurrent rotation now reads the rotated row first. The setup package's client mock implements the new method.
- Tests: `TestClientService_MutationsReadTheClientUnderARowLock` (fails without the fix) and `TestClientRepository_FindByUUIDAndTenantIDForUpdate`.
- Not done: gRPC `UpdateClient` still sends no `expected_updated_at` (last writer wins there, now serialized). URI mutations are not locked.
