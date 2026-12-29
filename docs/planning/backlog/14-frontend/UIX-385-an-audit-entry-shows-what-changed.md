# UIX-385: An audit entry shows what each field was and what it became

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

A change was shown as two blocks of JSON to compare by eye.

## Change

A table with the field, the value before and the value after, in the words of the forms.

## Tests

`web/console/src/pages/audit-log/readChanges.test.ts`.
