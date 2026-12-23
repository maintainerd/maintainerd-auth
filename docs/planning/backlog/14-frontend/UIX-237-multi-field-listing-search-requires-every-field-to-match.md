# UIX-237: A listing search that maps to several fields finds a row only when the term is in all of them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-SVC-80) |
| Mode | Both |
| Component | `web/console/src/components/data-table/useServerDataTable.ts:187-189` (the term is sent once per search field), `web/console/src/pages/services/components/ServiceListing.tsx:12` (`SEARCH_FIELDS = ["name", "display_name", "description", "version"]`); the server ANDs the per-field filters (`ServiceFilterDTO`) |
| Standard | A search box whose placeholder says "by name, display name, description, or version" matches any of them (users and roles use one `search` parameter) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
`useServerDataTable` copies the typed term onto every field in `searchFields` (`name=<t>&display_name=<t>&description=<t>&version=<t>`). The backend applies each as its own filter and ANDs them, so a service is found only when the term is in its name, display name, description **and** version. Typing the exact name of a service finds nothing unless its description and version repeat the name. It is the same bug class as UIX-232 (clients), in the shared hook.

## Evidence
- Case C-SVC-80: a service `qa-svc-<hex>` with display name `QA qa-svc-<hex>`, description `QA seeded service` and version `v1.0.0`; typing `qa-svc-<hex>` shows no row.
- The service listing's QA helpers have to seed the name into description and version to reach a row at all.
- Also seen in C-POL-80: the Policies listing sends `name`, `description` and `version` (`PolicyListing.tsx:10`); a policy with a plain description is not found by its own name.
- Also seen in C-PRM-20: the Permissions listing sends `name` and `description` (`PermissionListing.tsx:11`); a permission is not found by its name alone.
- Also seen in C-API-100b: the APIs listing sends `name` and `display_name`; an API is not found by its name alone.
- The Permissions listing declares `["name", "description"]` and has the same shape (`PermissionListing.tsx:11`).

## Impact / failure scenario
Operators cannot find a service by its name and conclude it was not created, or create a duplicate that the uniqueness check then refuses.

## Recommended fix
Send one `search` parameter that the server matches against the fields with OR (as users and roles do), or have the list filter treat the search fields as an OR group.

## Acceptance criteria
- [ ] Typing a service's name, display name, description or version finds it.
- [ ] Case C-SVC-80 passes without `knownBug`.

## Tests to add
- Go: a service list filter with `search` matching any field. Console: `useServerDataTable.test.tsx` (one `search` param).
- Remove the `knownBug('UIX-237', …)` line from case C-SVC-80 in `web/e2e/tests/console/services/access.spec.ts`.
