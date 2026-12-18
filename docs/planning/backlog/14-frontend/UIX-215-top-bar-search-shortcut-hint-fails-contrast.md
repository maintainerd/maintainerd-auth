# UIX-215: The top bar's ⌘K shortcut hint fails colour contrast on every console page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-75) |
| Mode | Both |
| Component | `web/console/src/components/navigation/FeatureSearch.tsx:123-125` |
| Standard | WCAG 2.2 SC 1.4.3 Contrast (Minimum); axe `color-contrast` (serious) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
The `<kbd>` hint inside the "Search features" combobox is drawn at `text-[10px] opacity-60`, which puts its contrast under 4.5:1 against the top-search background. axe flags it on every page that shows the top bar.

## Evidence
- `FeatureSearch.tsx:123`: `<kbd className="… text-[10px] opacity-60 md:inline-flex">`.
- Cases C-USR-16 and C-USR-75: `color-contrast (serious): Elements must meet minimum color contrast ratio thresholds — 1 node(s): kbd`.

## Impact / failure scenario
Low-vision users cannot read the shortcut. Every axe scan of a console page reports it, so area lanes have to exclude it (`HEADER_KBD` in `web/e2e/tests/console/users/users.ts`) until it is fixed.

## Recommended fix
Drop the `opacity-60` and use a muted foreground token that meets 4.5:1 on `--md-top-search-hover`, or mark the hint `aria-hidden` and keep it decorative with the shortcut announced through the combobox's `aria-keyshortcuts`.

## Acceptance criteria
- [ ] axe reports no `color-contrast` violation in the top bar, in light and dark themes.
- [ ] `HEADER_KBD` is removed from the Users specs.

## Tests to add
- Console: `src/test/a11y.test.tsx` renders the top bar.
- Remove the `knownBug('UIX-215', …)` line from case C-USR-75 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-18

Fixed at the root: the shortcut hint no longer uses `opacity-60`; it is drawn with the solid `bg-background` / `text-foreground` tokens, which hold AA contrast in both themes whatever the top bar's branding colours are.

Files: `FeatureSearch.tsx`.

Tests: `FeatureSearch.test.tsx` (no opacity, solid tokens; jsdom cannot compute contrast); case C-USR-75 un-marked and `HEADER_KBD` / `KNOWN_FORM_A11Y` removed from the Users specs.
