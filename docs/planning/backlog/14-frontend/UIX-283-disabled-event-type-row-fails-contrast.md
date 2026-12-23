# UIX-283: The row of a disabled event type is dimmed with opacity-50 and its key and description fail the contrast threshold

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-EVT-38) |
| Mode | Both |
| Component | `web/console/src/pages/event-types/index.tsx` (`cn("min-w-0 space-y-1", !enabled && "opacity-50")`) |
| Standard | WCAG 1.4.3 Contrast (Minimum), 4.5:1 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
A type the tenant has switched off is shown dimmed by halving the opacity of its key (`code`) and description (`p`). Muted text at 50% opacity falls below 4.5:1 on the card background, so axe reports `color-contrast (serious)` on both nodes. The state is also conveyed by colour/opacity alone next to the switch.

## Evidence
- Case C-EVT-38: with one type switched off, `expectAccessible` on the Event Types tab reports `color-contrast … .opacity-50 > .gap-2.flex.items-center > code | .opacity-50 > p`.

## Impact / failure scenario
People with low vision cannot read which event is off or what it is; the dimmed rows are the rows an admin most needs to read when something is not being delivered.

## Recommended fix
Show a disabled type with a text label ("Off") and a strikethrough or muted token that meets 4.5:1, not with opacity.

## Acceptance criteria
- [ ] A scan of the tab with a type switched off is clean.
- [ ] Case C-EVT-38 passes without `knownBug`.

## Tests to add
- Console: an axe check of the row in both states.
- Remove the `knownBug('UIX-283', …)` line from C-EVT-38.
