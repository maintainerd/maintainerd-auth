# IAM-041: The API accepts service names with spaces and capitals, a blank version, and treats "QA-X" and "qa-x" as two services

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-SVC-07 and C-SVC-09) |
| Mode | Both |
| Component | `internal/iam/validation_service.go:10-33` (`Length(3, 50)` and `Length(1, 20)` only), `internal/iam/service_service.go:225` (`FindByNameAndTenantID`, exact match), `web/console/src/lib/validations/serviceSchema.ts:27-35` (`/^[a-z0-9-]+$/`) |
| Standard | The server enforces every rule the console shows (roles do: `validation_role.go`); same class as TEN-027 (clients) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The console restricts a service name to lowercase letters, digits and hyphens, and a version to a non-blank value. The server checks only the length. A crafted `POST /services` with name `Has Spaces And Caps` or version `"   "` is created, and a service whose name differs from an existing one only by case is created too, because the duplicate check compares the exact string. The name is used "for communications and events", so a name with spaces or two names differing by case is hostile to every consumer of it.

## Evidence
- Case C-SVC-07: `POST /api/v1/services {name: "Has Spaces And Caps", …}` and `{version: "   ", …}` answer 201 instead of 400.
- Case C-SVC-09: after creating `qa-svc-<hex>`, creating `QA-SVC-<HEX>` answers 201 instead of 400/409.

## Impact / failure scenario
Any client that bypasses the console (the API, an SDK, Terraform) creates names the console cannot render back into its own form (the edit form strips them), and two services that differ only by case.

## Recommended fix
Validate the name against the same pattern as the console (`^[a-z0-9-]+$`), reject a whitespace-only version, and compare names case-insensitively (or normalise to lowercase on write, with a unique index on `(tenant_id, lower(name))`).

## Acceptance criteria
- [ ] `POST`/`PUT /services` with a name outside `^[a-z0-9-]+$` answers 400 with the rule's message.
- [ ] A blank version answers 400.
- [ ] A name that differs from an existing one only by case answers 409.
- [ ] Cases C-SVC-07 and C-SVC-09 pass without `knownBug`.

## Tests to add
- Go: `validation_service_test.go` (pattern, blank version) and `service_service_test.go` (case-insensitive duplicate).
- Remove the `knownBug('IAM-041', …)` lines from cases C-SVC-07 and C-SVC-09 in `web/e2e/tests/console/services/form.spec.ts`.
