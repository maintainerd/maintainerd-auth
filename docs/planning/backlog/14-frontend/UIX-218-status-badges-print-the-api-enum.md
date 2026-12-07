# UIX-218: Status badges and the status filter print the API enum ("suspended") instead of catalog copy

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-63) |
| Mode | Both |
| Component | `web/console/src/components/badges/StatusBadge.tsx:42-54`, `web/console/src/pages/users/components/UserListing.tsx:11-13` (filter options) |
| Standard | UIX-018 (all copy from the catalog) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
`StatusBadge` renders `{label ?? status}` and capitalises it with CSS, so the text node is the raw enum (`suspended`). Screen readers and copy-paste get the lower-case API value, and a translation of the console could never translate it. The Users filter lists the raw values `active`, `inactive`, `pending`, `suspended`, `deleted` as checkbox labels. The status toast interpolates the enum too: "User status updated to inactive".

## Evidence
- `StatusBadge.tsx:49,54`: `className="… capitalize"`, `{label ?? status}`.
- Case C-USR-63: the listing row's text is `…suspended…`, not `Suspended`; the details badge the same.
- `UserListing.tsx:11-13`: `STATUS_OPTIONS = ["active", "inactive", "pending", "suspended"]` passed as labels.

## Impact / failure scenario
The console cannot be localised for statuses, and assistive tech reads API values.

## Recommended fix
Map each status to `status.*` catalog keys in `StatusBadge` (the `status.json` area exists) and pass translated labels to the filter groups and the status toast.

## Acceptance criteria
- [ ] The listing, the details badge and the filter show `Suspended` from the catalog.
- [ ] `npm run lint` keeps passing (no literal copy).

## Tests to add
- Console: `StatusBadge.test.tsx` asserts the text node, not the CSS.
- Remove the `knownBug('UIX-218', …)` line from case C-USR-63 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.
