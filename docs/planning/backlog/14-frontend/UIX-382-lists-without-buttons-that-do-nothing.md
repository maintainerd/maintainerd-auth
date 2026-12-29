# UIX-382: Lists show page buttons only when there is another page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

A list of three rows had four page buttons and a size chooser.

## Change

A list that fits on one page says how many there are. The buttons come with the second page.

## Tests

`web/console/src/components/data-table/DataTablePagination.test.tsx`.
