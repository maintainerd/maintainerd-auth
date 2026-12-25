# PLT-053: POST /branding accepts a template with no name, and any number of templates with the same name, in any letter case

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-BRD-10, C-BRD-11, C-BRD-23) |
| Mode | Backend |
| Component | `internal/branding/validation_branding.go:26-71` (`Name`: `Length(0, 100)` only), `internal/branding/service_branding.go` (create and update) |
| Standard | A name the form requires is required by the server; a name that identifies a resource is unique (docs/qa/README.md, cases B and E) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The form requires a name of 2–100 characters. The server's only rule is `Length(0, 100)`: `{}` and `{"company_name":"x"}` create a nameless template, and two templates may share a name or differ only by case. The details and delete dialogs address templates by name ("type the branding name to confirm"), the Themes grid sorts and searches by it, and the system templates are found by name for restore.

## Evidence
- C-BRD-10: POST `{}`, `{"name":""}`, `{"name":"   "}` → 200, a template with an empty name.
- C-BRD-11 and C-BRD-23: create or rename onto an existing name → 200/200, two templates with the name.

## Impact / failure scenario
Cards with no title ("Untitled"), ambiguous delete confirmations, and a user template that shadows a system theme name.

## Recommended fix
Require a trimmed name of 2–100 characters, and enforce uniqueness per tenant (case-insensitive) with a 409 that the form puts on the Name field.

## Acceptance criteria
- [x] An empty name is refused with 400; a duplicate name with 409.
- [x] Cases C-BRD-10, C-BRD-11 and C-BRD-23 pass without `knownBug`.

## Tests to add
- Go: validation and service tests. Remove the three `knownBug('PLT-053', …)` lines.

## Fix 2026-12-24
- Validation: `Name` is required, trimmed, 2-100 characters (`validBrandingName`). Service: `Create` and a rename in `UpdateByUUID` call `ensureNameFree`, which answers 409 when the tenant already has a theme (system themes included) with the name in any letter case; keeping a theme's own name is not a rename. The handler stores the trimmed name.
- Not done here: showing the 409 on the form's Name field (console).
- Tests: `TestBrandingUpdateRequestDTO_Validate_Name`, `TestBrandingService_NameIsUniquePerTenant`. C-BRD-10, C-BRD-11 and C-BRD-23 no longer carry `knownBug`.
