# UIX-327: Borders of inputs and outlined buttons look too heavy

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design |
| Severity | Low |
| Confidence | Confirmed (owner's screenshots of the console) |
| Mode | Both |
| Component | `internal/branding/branding_theme_defaults.go`, `web/platform/src/styles/controls.css` |

## Summary
UIX-201 darkened the 1px border of inputs, date pickers and outlined buttons from `#d1d8e2` to `#838b98` to reach 3:1 against white (WCAG 1.4.11). Next to the soft card and table borders it reads as a thicker line, and the owner finds it does not belong to the design.

## Acceptance criteria
- [x] Inputs, textareas, selects, date pickers and outlined buttons have the light border again, in both apps and in all three system themes.
- [x] Existing installs get it too, unless they edited the theme.
- [x] A switch that is off stays as visible as it was.
- [x] People who ask their system for more contrast get the darker border.

## Fix 2026-12-26
- `InputBorder` is `#d1d8e2` (dark theme `#3b4048`); the new `SwitchOff` keeps the old colour. The new theme hashes are recorded, so unedited system themes are refreshed at the next start.
- Both apps import `controls.css`: the same colour before the theme has loaded, and the darker one under `prefers-contrast: more`.
- Trade-off, decided by the owner: the resting border is about 1.4:1 against white, below the 3:1 of WCAG 1.4.11. Labels, focus rings and error states keep their contrast.
