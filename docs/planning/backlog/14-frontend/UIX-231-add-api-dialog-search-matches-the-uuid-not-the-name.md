# UIX-231: The search box of "Add API to Client" matches the API's UUID, so typing its name finds nothing

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-133) |
| Mode | Both |
| Component | `web/console/src/pages/clients/details/components/AddClientApiDialog.tsx:178-190` |
| Standard | A search box searches what the list shows |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
The picker is a `cmdk` command list whose items carry `value={api.api_id}`. `cmdk` filters on the item `value`, so the visible name and display name are never searched: "Auth API" leaves "No APIs found." although the API is listed above it. The Add Permissions dialog on a role does not have the problem (its search runs on the server).

## Evidence
- Case C-CLI-133 fills "Search APIs…" with a seeded API's display name: no option matches.

## Impact / failure scenario
With dozens of APIs the operator has to scroll the list; the search box looks broken.

## Recommended fix
Give each `CommandItem` a `value` (or `keywords`) made of `display_name` and `name`, keeping the id for selection, or search on the server.

## Acceptance criteria
- [ ] Typing part of an API's name or display name narrows the list to it.
- [ ] Case C-CLI-133 passes without `knownBug`.

## Tests to add
- Console: a dialog test that types a display name and expects the option.
- Remove the `knownBug('UIX-231', …)` line from case C-CLI-133.
