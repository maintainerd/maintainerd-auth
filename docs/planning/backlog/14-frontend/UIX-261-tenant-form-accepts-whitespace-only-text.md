# UIX-261: The tenant form and the server accept a display name and a description made only of spaces

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-90; the TEN-028 class) |
| Mode | Both |
| Component | `web/console/src/lib/validations/tenantSchema.ts` (`display_name` and `description`), `internal/tenant/validation_tenant.go` (`Required` + `Length(8, 200)` count spaces) |
| Standard | A required text field is not satisfied by whitespace |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
yup's `required` and ozzo's `Required` + `Length` treat a string of spaces as present. A tenant with display name `"     "` and description of eight spaces is created. The console renders `display_name` as the tenant's label everywhere (listing, header, page title), so it shows blank.

## Evidence
- Case C-TEN-90 fills five spaces and eight spaces and submits: no error appears and `POST /tenants` is sent.

## Impact / failure scenario
A tenant with no visible name in the listing, the header and the Edit title.

## Recommended fix
Trim in the yup schema (`.trim()`) and in the DTO (`strings.TrimSpace` before `Required`/`Length`), as TEN-028 recommends for clients.

## Acceptance criteria
- [ ] Whitespace-only display name and description are refused on the field and by the server (400).
- [ ] Case C-TEN-90 passes without `knownBug`.

## Tests to add
- Console: `tenantSchema` tests; Go: DTO table tests. Remove the `knownBug('UIX-261', …)` line from C-TEN-90 in `web/e2e/tests/console/tenants/create.spec.ts`.

## Fix
`tenantSchema` trims the display name and the description before `required` and the length rules; the server's DTOs refuse a display name of only whitespace and count the description without its outer whitespace (`notWhitespaceOnly`, `trimmedRuneLength`). Vitest: `tenantSchema.test.ts`; Go: `validation_tenant_test.go`. The marker is removed from C-TEN-90.
