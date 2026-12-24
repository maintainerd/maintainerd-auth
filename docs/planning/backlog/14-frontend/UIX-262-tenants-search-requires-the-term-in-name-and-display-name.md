# UIX-262: The Tenants listing search finds a tenant only when the term is in both its name and its display name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-101; the UIX-237 class) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/components/TenantListing.tsx:11` (`SEARCH_FIELDS = ["name", "display_name"]`), `internal/tenant/types.go:185` (`TenantFilterDTO` has no `search`; the per-field filters are ANDed) |
| Standard | A search box matches any of the fields its placeholder names (users, roles and, after UIX-237, services and APIs use one `search` parameter) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
UIX-237 moved the shared listings to one `search` parameter that the server matches against any text column. The Tenants listing still sends one parameter per field, and the tenant list filter ANDs them, so a tenant is found only when the term is in its name and its display name. The placeholder says "Search tenants by name or display name…".

## Evidence
- Case C-TEN-101: a tenant `qa-dn-<hex>` renamed to display name `Zebra Corp-<hex>`; searching the display name finds no row.
- Case C-TEN-100 only passes because the QA helper seeds the name into the display name (`QA <name>`).

## Impact / failure scenario
An operator searches for a customer by the name on the contract and concludes the tenant does not exist.

## Recommended fix
Add a `search` filter to `TenantFilterDTO` that ORs name and display name (as the other listings do) and send one `search` parameter from `TenantListing`.

## Acceptance criteria
- [ ] A tenant is found by its name alone or by its display name alone.
- [ ] Case C-TEN-101 passes without `knownBug`.

## Tests to add
- Go: tenant list filter with `search`. Remove the `knownBug('UIX-262', …)` line from C-TEN-101 in `web/e2e/tests/console/tenants/access.spec.ts`.

## Fix
`TenantFilterDTO` gains `search`, passed through the service filter to `FindPaginated`, which ORs the name, display name and description with `database.ApplySearch`; `TenantListing` sends the one `search` parameter. Go: handler and repository tests; Vitest: `TenantListing.test.tsx`, `useTenants.test.tsx`. The marker is removed from C-TEN-101.
