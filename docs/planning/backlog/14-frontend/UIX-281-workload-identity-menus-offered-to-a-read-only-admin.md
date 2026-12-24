# UIX-281: The workload identity row menu and details header offer Edit, Activate/Deactivate and Delete to an admin who may only read

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-61) |
| Mode | Both |
| Component | `web/console/src/pages/workload-identity/components/WorkloadIdentityActions.tsx` (no `useCan`), `pages/workload-identity/details/components/WorkloadIdentityHeader.tsx` |
| Standard | UIX-009 / UIX-217 / UIX-233 (the console hides what the server would refuse) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The items are built without `useCan`. A `workload-identity-federation:read`-only admin gets View Details, Edit Federation, Deactivate Federation and Delete Federation in the row menu, and the Edit button and the menu on the details header; each ends in a 403 toast (C-WLI-62 shows the server refuses all three writes).

## Evidence
- Case C-WLI-61: the row menu of that admin lists four items instead of View Details only; the details header shows Edit and the menu.

## Impact / failure scenario
Not a hole (the API refuses), but read-only operators are invited to do things that fail, and the red Deactivate/Delete confirms look real.

## Recommended fix
Filter the items and buttons with `useCan("workload-identity-federation:update" | ":delete")` as UIX-233 did for roles and clients; `RowActions` already renders nothing for an empty menu.

## Acceptance criteria
- [ ] A read-only admin sees View Details only and no write button on the details page.
- [ ] Case C-WLI-61 passes without `knownBug`.

## Tests to add
- Console: action tests with a read-only permission set, as `RoleActions.test.tsx`.
- Remove the `knownBug('UIX-281', …)` line from C-WLI-61.
