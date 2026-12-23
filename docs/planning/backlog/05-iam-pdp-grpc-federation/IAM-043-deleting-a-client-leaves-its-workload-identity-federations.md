# IAM-043: Deleting a client leaves its workload identity federations listed and active

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-56) |
| Mode | Both |
| Component | `internal/platform/database/migration/028_create_workload_identity_federations_table.go` (`ON DELETE CASCADE` on `clients`), `internal/client/service_client.go` (`DeleteByUUID` soft-deletes), `internal/federation/service_workload_identity_federation.go` |
| Standard | A trust rule never outlives the identity it issues tokens as |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The federation table references `clients(tenant_id, client_id)` with `ON DELETE CASCADE`, but clients are soft-deleted (`deleted_at`), so the cascade never runs. `DELETE /clients/{id}` answers 200 and the client's federations remain in `GET /workload-identity-federations`, still active, pointing at a deleted client.

## Evidence
- Case C-WLI-56: seed a federation, delete its client (200), then `GET /workload-identity-federations/{id}` answers 200 and the federation is in the list with `is_active: true`.

## Impact / failure scenario
The kill switch for a client does not reach its keyless trust: the rule stays in force and can only be removed by someone who finds it. If the exchange does not re-check the client's state it keeps minting tokens for a deleted identity.

## Recommended fix
On client delete, delete (or deactivate) the client's federations in the same transaction, or refuse the delete while federations exist; and make the exchange refuse a federation whose client is deleted or inactive.

## Acceptance criteria
- [ ] After a client delete, its federations are gone (or the delete is refused with the reason).
- [ ] Case C-WLI-56 passes without `knownBug`.

## Tests to add
- Go: a service test (client delete with a federation) and an exchange test with a deleted client.
- Remove the `knownBug('IAM-043', …)` line from C-WLI-56.
