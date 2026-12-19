# IAM-036: The API accepts API names with capitals, spaces and punctuation, and treats "QA-X" and "qa-x" as two APIs

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-API-09) |
| Mode | Both |
| Component | `internal/iam/validation_api.go:12-14` (`Required` + `Length(3, 50)` only), `internal/iam/repository_api.go:91-95` (`FindByName`, `name = ?` exact match), `web/console/src/lib/validations/apiSchema.ts:41-52` (`/^[a-z0-9-]+$/`) |
| Standard | The server enforces every rule the console shows (roles do: `validation_role.go`); same class as TEN-027 (clients) and IAM-041 |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The console restricts an API name to lowercase letters, digits and hyphens ("used for communications and events"). The server checks only the length, and its duplicate check compares the exact string. `POST /apis` with `QA Bad Name!` is created, and `QA-API-X` is created next to `qa-api-x`.

## Evidence
- Case C-API-09: `POST /api/v1/apis {name: "QA Bad Name!<hex>", …}` answers 201 instead of 400.
- During exploration the same request with the upper-cased name of an existing API answered 201, while the exact name answered 409 ("<name> api already exists").

## Impact / failure scenario
Any caller that bypasses the console (the API, an SDK, Terraform) creates names the console cannot round-trip (the edit form strips them), and two APIs that differ only by case.

## Recommended fix
Validate the name against the console's pattern in `APICreateRequestDTO` and `APIUpdateRequestDTO`, and compare names case-insensitively (or normalise to lowercase on write, with a unique index on `(tenant_id, lower(name))`).

## Acceptance criteria
- [ ] `POST /apis` and `PUT /apis/{id}` answer 400 for a name outside `^[a-z0-9-]+$`.
- [ ] A name differing only by case from an existing API is refused.
- [ ] Case C-API-09 passes without `knownBug`.

## Tests to add
- Go: `validation_api_test.go` (pattern), `service_api_test.go` (case-insensitive duplicate).
- Remove the `knownBug('IAM-036', …)` line from C-API-09 in `web/e2e/tests/console/apis/create.spec.ts`.
