# UIX-243: A server-searched select shows its placeholder again after the pick, though the value is set

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-PRM-01) |
| Mode | Both |
| Component | `web/console/src/components/inputs/FormSearchableSelectField.tsx:101,129-136` (`selected`, `commit`), used by `web/console/src/pages/permissions/components/PermissionCreateDialog.tsx` (API picker, 20 per page) |
| Standard | A chosen value must stay visible in its control |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
In a select whose options are searched on the server, choosing an option sets the form value, but the trigger goes back to the placeholder ("Select API") as soon as the popover closes. The person cannot tell which API they picked, and may pick again or abandon a form that is in fact valid.

## Evidence
- `FormSearchableSelectField.tsx:101`: `const selected = options.find((option) => option.value === effectiveValue)` looks the label up in the **currently loaded** options only.
- `commit()` (`:129-136`) clears the search term when the search is controlled (`onSearchChange?.("")`), so the parent refetches the unfiltered first page (`PermissionCreateDialog` asks for 20 APIs sorted by display name). An API outside that first page is no longer in `options`, so `selected` is `undefined` and the trigger shows the placeholder.
- Case C-PRM-01 (and every other case that picks an API): search the API's display name, click the single option; the combobox reads "Select API", yet Create Permission succeeds with that `api_id`. With 20 or fewer APIs in the tenant the label survives, so the bug appears once a tenant has more than one page of APIs.

## Impact / failure scenario
A tenant with more than 20 APIs picks an API for a new permission and sees "Select API" again. The form accepts the submit, so the permission goes to an API the person can no longer see selected, or they pick another one by mistake. The same component serves other server-searched pickers.

## Recommended fix
Keep the chosen option in component state (`setSelectedOption(option)` in `commit`, seeded from an optional `selectedLabel` prop for edit forms) and render its label whenever it is missing from `options`. No backend change.

## Acceptance criteria
- [ ] After choosing an option found by search, the trigger shows that option's label, also when the unfiltered first page does not contain it.
- [ ] An edit form that opens with an existing value shows its label.

## Tests to add
- Console: `FormSearchableSelectField.test.tsx` (controlled search; selected option missing from the refreshed options keeps its label).
- Remove the `knownBug('UIX-243', …)` line from the cases that carry it (`web/e2e/tests/console/permissions/`).
