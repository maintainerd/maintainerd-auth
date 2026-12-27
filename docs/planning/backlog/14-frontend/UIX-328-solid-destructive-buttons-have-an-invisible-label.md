# UIX-328: Solid destructive buttons have an invisible label

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reported by the owner on the live demo, reproduced) |
| Mode | Both |
| Component | `web/platform/src/styles/controls.css`, `@maintainerd/maintainerd-ui` 0.3.0 `styles/brand/buttons.css` |

## Summary
Every solid destructive button in the console and the identity app shows its label in the button's own red, so it looks empty: Delete, Revoke, Sign out everywhere, Delete my account. The package keeps red text buttons red with `[data-slot="button"][class*="text-destructive"]`, and that substring is also in `text-destructive-foreground`, the class of the solid variant.

The accessibility scans did not see it: axe reports text in exactly the colour of its background as "incomplete", not as a violation, and the helper read only violations.

## Acceptance criteria
- [x] The label of a solid destructive button is readable at rest and on hover, in both apps.
- [x] Red text buttons stay red.
- [x] An accessibility scan fails when text has the colour of its background.
- [ ] The package's own rule excludes the solid variant (next release of `maintainerd-ui`); then the override in `controls.css` goes.

## Fix 2026-12-27
- `controls.css`, which both apps import after the package, sets the label colour of the solid variant from the theme.
- `expectAccessible` turns axe's `equalRatio` result into a failure.
