# UIX-318: A withdrawn consent renders an icon-only button with no accessible name

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-140) |
| Mode | Both |
| Component | `web/identity/src/pages/account/data/ConsentsCard.tsx:40-55` (`SettingsActionRow` with `action={undefined}` once `accepted` is false) and `web/identity/src/components/settings` `SettingsActionRow` |
| Standard | WCAG 2.1 SC 4.1.2 Name, Role, Value; axe `button-name` (critical) |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
After a consent is withdrawn, its row has no action, and `SettingsActionRow` falls back to a ghost icon button (an svg only) in its `div.shrink-0`. The button has no text and no `aria-label`; axe reports `button-name (critical)`. Before the withdrawal (a "Withdraw" button) the page is clean.

## Evidence
- Case I-ACC-140: withdraw a consent, scan: `button-name (critical): Buttons must have discernible text — 1 node(s)`; the node is a `ghost`/`sm` `Button` containing only an `<svg>`, inside `div.shrink-0` of the withdrawn row.

## Impact / failure scenario
A screen-reader user hears an unnamed "button" on every withdrawn consent, and does not know what it does (or that it does nothing).

## Recommended fix
Render no button when the row has no action, or give the fallback a name and a purpose; fix it in `SettingsActionRow` so other rows are covered.

## Acceptance criteria
- [ ] A withdrawn consent row has no unnamed button; axe is clean.
- [ ] Case I-ACC-140 passes without `knownBug`; drop the `exclude: ['div.shrink-0 > button']` in I-ACC-137.

## Tests to add
- Remove the `knownBug('UIX-318', …)` line in `web/e2e/tests/identity/account/data.spec.ts`.
