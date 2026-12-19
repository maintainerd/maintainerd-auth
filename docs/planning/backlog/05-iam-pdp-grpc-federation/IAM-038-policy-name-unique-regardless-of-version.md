# IAM-038: A policy name is unique per tenant whatever the version, but the service checks name+version: a duplicate with another version gets a generic 409 no form can place

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-08 and C-POL-46) |
| Mode | Both |
| Component | `internal/iam/service_policy.go:378,481` (`FindByNameAndVersion`), `internal/platform/database/migration/008_create_policies_table.go:54` (`uq_policies_tenant_name ON (tenant_id, name)`) |
| Standard | A conflict names the field that conflicts (case E: refused on the field) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The service looks for an existing policy with the same name AND version and answers `policy with name 'x' and version 'v' already exists`. The table, however, is unique on `(tenant_id, name)` only. Creating or renaming to a name that exists with a different version skips the service check and hits the unique index, which answers `409 A record with these values already exists`. That text names no field, so the form can only toast it. It also shows the version is not a real dimension of the policy: two versions of one name can never coexist.

## Evidence
- Case C-POL-08: POST a policy whose name exists with version `v1` and version `v2` → 409 `A record with these values already exists`; the form shows it as a toast only (C-POL-07, same name and version, is placed on the field).
- Case C-POL-46: renaming a policy onto another's name gives the same generic 409.

## Impact / failure scenario
Authors who bump the version to publish a new revision under the same name get an unexplained conflict; the UI offers no pointer to the Name field.

## Recommended fix
Check by name in the service (`FindByName`), drop the name+version wording, and return `policy with name 'x' already exists` so the console maps it onto Name (or document and enforce versioning if versions are meant to coexist).

## Acceptance criteria
- [ ] A duplicate name with any version answers 409 with a message that names the name, shown on the Policy Name field.
- [ ] Cases C-POL-08 and C-POL-46 pass without `knownBug`.

## Tests to add
- Go: service test for name conflict with another version. Remove the `knownBug('IAM-038', …)` lines from C-POL-08 (`create.spec.ts`) and C-POL-46 (`edit.spec.ts`).
