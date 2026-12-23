# UIX-277: "Clear search & filters" clears the list but leaves the filters in the URL, so a reload applies them again

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-AUD-29) |
| Mode | Both |
| Component | `web/console/src/components/data-table/useServerDataTable.ts` (the effect that mirrors state to the URL copies `searchParams` and only sets non-empty values, never deletes) |
| Standard | The URL is the list's state (shareable and reload-safe) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The mirror effect starts from the current `URLSearchParams` and calls `params.set(key, …)` only for filters that have values. When the filters are cleared the keys are not removed, so `?resource_type=role&outcome=failure` stays in the address bar. Reloading, or sharing the link, brings the cleared filters back. Search text and filters set through the toolbar are affected the same way. Every listing that uses the hook is affected.

## Evidence
- Case C-AUD-29: open the audit log with `resource_type=role&outcome=failure` (no rows), press "Clear search & filters": rows appear, the URL still holds both filters; after a reload "No results found" is back.

## Impact / failure scenario
An admin clears a filter, bookmarks or reloads, and sees the old filtered (often empty) list: the empty state is read as "no data".

## Recommended fix
Delete the key from `params` when a filter, the search or a sort is empty, in the mirror effect.

## Acceptance criteria
- [ ] After clearing, the URL holds no filter and a reload shows the unfiltered list.
- [ ] Case C-AUD-29 passes without `knownBug`.

## Tests to add
- Console: `useServerDataTable.test.tsx` — set then clear a filter and assert `location.search`.
- Remove the `knownBug('UIX-277', …)` line from C-AUD-29.
