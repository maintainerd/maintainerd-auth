# UIX-273: The open list of a select has a scrollable viewport that is not keyboard-focusable (axe `scrollable-region-focusable`)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-45) |
| Mode | Both |
| Component | the shared `Select` content in `@maintainerd/maintainerd-ui` as used by `FormSelectField` (viewport `.p-1`) |
| Standard | WCAG 2.1.1 Keyboard (axe `scrollable-region-focusable`) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
With a select open (the Event type list of Create Event Route has 45 options), axe reports a scrollable region with no keyboard access on the list's viewport. No other lane scanned an open select list, so the rule has not shown up before; every `FormSelectField` is affected the same way.

## Evidence
- Case C-EVT-45: open Create Event Route, open Event type; `expectAccessible` on the listbox reports `scrollable-region-focusable (serious): … .p-1`.

## Impact / failure scenario
Keyboard users can still move through the options with the arrow keys; the violation is the scroll container itself not being reachable, which axe treats as a failure of WCAG 2.1.1 for long lists.

## Recommended fix
Give the viewport `tabIndex={0}` with an accessible name (or make the options the only focus stops and mark the viewport `role="presentation"` per the library's guidance), in the shared select content.

## Acceptance criteria
- [ ] An axe scan of an open select list is clean.
- [ ] Case C-EVT-45 passes without `knownBug`.

## Tests to add
- Console: an axe test of the select content in the library.
- Remove the `knownBug('UIX-273', …)` line from C-EVT-45.

## Fix
The shared Select content belongs to the published `@maintainerd/maintainerd-ui` package, which this repository cannot edit, so `FormSelectField` (the one place every list is built) makes the open list's viewport a focus stop (`tabindex=0`, `role=group`, named after the field). Vitest: `FormSelectField.test.tsx`. The scrolled-list axe scan itself needs the stack; the marker is removed from C-EVT-45.
