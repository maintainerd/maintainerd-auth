# TEN-029: A tenant display name over 255 characters is answered 500: the request has no length rule and the column is varchar(255)

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-08) |
| Mode | Both |
| Component | `internal/tenant/validation_tenant.go` (`TenantCreateRequestDTO` and `TenantUpdateRequestDTO` have no `DisplayName` rule), `internal/platform/database/migration/001_create_tenants_table.go:14` |
| Standard | A refused input is a 4xx with the reason, never a 500 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The console limits the display name to 255 characters; the API does not. `POST /tenants` with a 256-character `display_name` reaches the database, fails on the column width and is answered `500`.

## Evidence
- Case C-TEN-08: `POST /api/v1/tenants` with `display_name` of 256 characters → 500 (expected 400).

## Impact / failure scenario
A client of the management API (not the console) gets an opaque 500 and an error in the server log for ordinary bad input; the same hole exists on update.

## Recommended fix
Add `validation.Field(&r.DisplayName, validation.RuneLength(0, 255))` to both DTOs (see IAM-040 for characters versus bytes).

## Acceptance criteria
- [ ] A display name over 255 characters is answered 400 on create and update.
- [ ] Case C-TEN-08 passes without `knownBug`.

## Tests to add
- Go: DTO tests at 255 and 256. Remove the `knownBug('TEN-029', …)` line from C-TEN-08 in `web/e2e/tests/console/tenants/create.spec.ts`.
