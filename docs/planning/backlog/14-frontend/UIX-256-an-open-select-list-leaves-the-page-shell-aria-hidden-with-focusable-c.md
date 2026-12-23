# UIX-256: An open select list leaves the page shell aria-hidden with focusable content and an unreachable scroll area

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-94) |
| Mode | Both |
| Component | `@maintainerd/maintainerd-ui` select (Radix) as used by `web/platform/src/components/form/FormSelectField.tsx` on `/account/settings` |
| Standard | WCAG 2.1 SC 4.1.2 / 2.1.1; axe `aria-hidden-focus` (serious), `scrollable-region-focusable` (serious) |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
With the Timezone list open, axe reports `aria-hidden-focus` on `.auth-account-shell` (the page shell is `aria-hidden` while it still contains focusable elements) and `scrollable-region-focusable` on the list's scroll area (`.p-1`, no keyboard access).

## Evidence
- Case I-ACC-94: `aria-hidden-focus (serious) … .auth-account-shell | scrollable-region-focusable (serious) … .p-1`.

## Impact / failure scenario
Screen-reader and keyboard users meet hidden-but-focusable controls behind the popover and a list they cannot scroll without a pointer.

## Recommended fix
Make the list's viewport focusable (`tabIndex=0` and a label) or let the options scroll the container; keep the shell `inert` (not only `aria-hidden`) while the popover is open. Re-check the console's selects, which share the primitive.

## Acceptance criteria
- [ ] axe reports neither rule with a select list open.
- [ ] Case I-ACC-94 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-256', …)` line in `web/e2e/tests/identity/account/settings.spec.ts`.
