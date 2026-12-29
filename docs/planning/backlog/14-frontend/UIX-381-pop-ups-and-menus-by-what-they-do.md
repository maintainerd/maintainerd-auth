# UIX-381: Pop-ups and menus look like what they do

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console, maintainerd-ui |

## Problem

Every question before an action had the same red look, also when it could be undone. Windows to pick from a list each worked in their own way.

## Change

- Red is only for what cannot be undone. Such an action still asks for the name to be typed.
- Every window to pick from a list has the search, the number picked and the same rows.
- The windows that give a user or a registration flow a role search all roles on the server. They looked only through the first 100.

## Tests

`web/console/src/components/dialog/*.test.tsx`; the dialog cases of every area in `web/e2e/tests/console`.
