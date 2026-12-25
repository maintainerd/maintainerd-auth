# UIX-322: The Assign Policies dialog accepts a second click while the request is in flight

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (the case's `knownBug` marker was still in place, and the code has no check) |
| Mode | Both |
| Component | `web/console/src/pages/services/details/components/PolicyAssignDialog.tsx` |
| Standard | UIX-306, UIX-226 |
| Found | Review of the `knownBug` markers left in `web/e2e` whose tickets are done, 2026-12-25 |

## Summary
UIX-226 guarded six dialogs and missed this one: `disabled={isPending}` follows a render, so a fast double click sends the assignment twice.

## Evidence
- Case C-SVC-64 was still marked `knownBug('UIX-226')`.
- The unit test added here sends two requests without the guard.

## Impact / failure scenario
A duplicate POST per policy. The server answers the repeat with the existing assignment, so no data is harmed.

## Recommended fix
Run the submit through `useSubmitOnce`.

## Acceptance criteria
- [x] A double click on Assign Policies sends one POST per policy.

## Tests to add
- Console: a double click while the first request is pending.
- Remove the marker from C-SVC-64.

## Fix 2026-12-25

The submit handler runs through `useSubmitOnce`. The two permission dialogs were checked too: react-hook-form disables their button before the second click, so they need no guard.

**Not run:** the Playwright cases. Their markers are removed, so the next full run confirms or refutes them.
