# UIX-302: The role rows of a registration flow and the branding theme cards contain their menu button inside a clickable element

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-REG-76, C-BRD-37 and C-BRD-85; the keyboard symptom by an exploratory probe) |
| Mode | Both |
| Component | `web/console/src/pages/registration-flows/details/components/RegistrationFlowRoles.tsx:105-125`, `web/console/src/pages/branding/templates/components/BrandingCard.tsx` |
| Standard | No interactive element is nested in another (WCAG 4.1.2). Same class as UIX-220 and UIX-234 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
Both lists make the whole row or card clickable and put the ⋯ menu button inside it. axe reports `nested-interactive` (serious): assistive technology cannot reach the inner button reliably. On a theme card the keyboard is worse: Enter on the ⋯ button is taken by the card, which opens the details page, so the card menu (Set as Active, Edit, Restore, Delete) cannot be opened without a pointer.

## Evidence
- C-REG-76: axe on a flow's Roles tab with one role: `nested-interactive`, 1 node.
- C-BRD-37 and C-BRD-85: axe on the Themes grid: `nested-interactive`, 8 nodes (every card).
- Exploratory probe (8 of 8 runs on an idle machine; not a committed case, because under load the menu sometimes wins the race): focus a card's ⋯ button and press Enter: the URL becomes `/branding/templates/{id}` and no menu opens. C-BRD-68 therefore opens the card menu with the pointer.

## Impact / failure scenario
Screen-reader and switch users cannot operate the card and row menus.

## Recommended fix
Make the card/row a non-interactive container with a real link or button for the primary action, and the menu a sibling, as the fixed user and role rows do.

## Acceptance criteria
- [x] axe finds no nested-interactive on the Roles tab and the Themes grid.
- [x] Enter on a card's menu button opens the menu.
- [x] Cases C-REG-76, C-BRD-37 and C-BRD-85 pass without `knownBug`.

## Tests to add
- Remove the three `knownBug('UIX-302', …)` lines; add a case that opens a card's menu with Enter.
