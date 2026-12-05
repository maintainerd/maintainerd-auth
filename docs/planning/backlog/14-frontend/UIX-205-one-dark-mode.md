# UIX-205: Two unrelated dark palettes, a `.dark` class nothing sets, and a seeded dark theme with white-on-blue buttons at 3.68:1

| Field | Value |
|---|---|
| Status | ✅ Done (toasts follow the mode in UIX-209) |
| Type | Design system |
| Severity | Medium |
| Confidence | Confirmed (grep; contrast computed) |
| Mode | Both |
| Component | `maintainerd-ui/src/styles/tokens/palette-dark.css`, `base/browser.css:27-29`; `internal/shared/branding_theme_defaults.go:136-191`; console `src/lib/branding/consoleTheme.ts:11-27`; identity `src/utils/branding.ts:79-97`; both `App.tsx` (`ToastContainer theme="light"`) |
| Standard | WCAG 2.2 AA 1.4.3, 1.4.11; CSS `color-scheme` |
| Found | Frontend audit 2026-12-03 |

## Summary
Dark mode exists twice and works once, badly:
1. **`.dark` in CSS** (Tailwind slate, hue 264.7, chroma 0.042) is never applied. No code adds the class, so every `dark:` variant in the primitives is dead.
2. **The seeded "dark" branding theme** (`#0d1117`, `#171e2c`, gray `#111827`/`#1f2937`) is what users get. It only recolours the tokens that branding maps:
   - `--input` and `--destructive` keep their light values in the console;
   - semantic literals stay light;
   - toasts are forced light.

## Evidence
- `grep -rE "classList.*dark|ThemeProvider|prefers-color-scheme" web/*/src` gives 0 hits.
- Seeded dark (`contrast_check.py`):
  - white on primary `#3b82f6` 3.68 (fail);
  - border `#1f2937` on card `#171e2c` 1.14 (invisible);
  - input/switch `#334155` 1.61 (fail);
  - `text-destructive` (light value) on card 3.50 (fail).
- Console maps `colors.border` to `--border`/`--sidebar-border` only (`consoleTheme.ts:27`), so `--input` stays `#d1d8e2` on the dark card (11.6:1 glare on unbranded inputs, checkboxes and selects).
- Autofill uses zinc `oklch(0.141 0.005 285.823)` (`base/browser.css:27`, `console/src/index.css:157`, `identity/src/index.css:965,973`), a fourth neutral hue.
- `ToastContainer theme="light"` at `console/src/App.tsx:201` and `identity/src/App.tsx:139`.
- `.dark` CSS: primary-foreground on blue-500 3.60 (fail).

## Impact
A tenant that picks the dark theme gets white-on-blue buttons that fail AA, invisible card edges, light pale boxes and light toasts on a dark page. It looks like a recolour, not a mode.

## Root cause
The CSS dark set came from the shadcn template. The branding dark set was designed separately. Nothing connects branding to `.dark` or `color-scheme`.

## Recommended fix
1. Replace **both** dark sets with the one dark palette in `DESIGN-SYSTEM.md` §3.4 (hue 258, `#0d1117` background kept, card `#151a21`, input `#656c78`, primary `#77a4f6` with `#091121` foreground). Put it in `palette-dark.css` and the Go "dark" `themePalette`.
2. Make the mode explicit: branding metadata gets `"mode": "light" | "dark"` (the system "dark" theme seeds `dark`). Both branding appliers set `document.documentElement.classList.toggle('dark', mode === 'dark')` and `style.colorScheme = mode`. Then every `dark:` variant and the dark semantic tokens (UIX-202) apply. For custom themes without `mode`, infer it from `appBackground` luminance < 0.2.
3. Map `colors.border` → `--input` in the console as identity does, or better, seed an explicit `inputBorder` colour key (it already exists as `InputBorder` in Go but is not in `colors`).
4. Remove the zinc autofill overrides. `color-scheme` plus the `--card`/`--foreground` autofill rule covers both modes.
5. Toasts follow the mode (UIX-209).
6. **Owner decision:** dark primary as a light tonal fill with dark text (default; one token, 7.53:1), or white text on `#2563eb` plus a new `--link` token (38 `text-primary` call sites).

## Acceptance criteria
- [ ] With the system "dark" theme active, `<html>` has `class="dark"` and `color-scheme: dark`.
- [ ] Every "Proposed, dark" pair in `contrast_check.py` passes, and the Go dark preset uses those values.
- [ ] No light-only surface appears in dark (client credentials, erasure, MFA, delivery pages, toasts, autofilled login).
- [ ] Switching the active theme light ↔ dark at runtime needs no reload.

## Tests to add
- `consoleTheme.test.ts` / `branding.test.ts`: applying a `mode: "dark"` theme adds `.dark` and `color-scheme`, and removing it restores light.
- Go: the dark `themePalette` meets AA (shared test with UIX-201).

## Related
UIX-201, UIX-202, UIX-209; DESIGN-SYSTEM.md §1.2 D2-D4, §3.4.

## Fix 2026-12-03
One dark palette (§3.4), using the owner's default: a tonal primary `#77a4f6` with `#091121` text. It replaces the slate `.dark` block in `maintainerd-ui` `palette-dark.css` and both app `index.css` copies: `#0d1117` background, `#151a21` card, `#1c2128` popover, `#656c78` input, `#2e333b` border, plus the dark state and semantic tokens.

The Go `dark` system theme uses the same values: card, text `#edf0f4`, muted `#9ca5b3`, border `#2e333b`, input `#656c78`, `#77a4f6`/`#8eb4fb` primary, `#283040` active nav, and the `#ed756e` destructive with dark text and the dark dots. A new `PrimaryText` field makes its primary and create buttons use dark text. Every theme's metadata now has `"mode": "light"|"dark"`.

Mode switching: the console's `applyConsoleTheme` (`consoleThemeMode`) and identity's `applyBranding` toggle `<html class="dark">` and `color-scheme` from `metadata.mode`. Without it they infer dark from an `appBackground` luminance under 0.2. Clear/cleanup restores light, and no reload is needed. `color-scheme` is declared on `:root` and `.dark`, and the zinc autofill overrides are removed (library `base/browser.css`, both apps).

The console already maps `components.input.borderColor` → `--input` and the destructive button → `--destructive`, so D4 holds.

Tests:
- `consoleTheme.test.ts` and identity `branding.test.ts`: mode → `.dark` + `color-scheme` and back.
- Go `TestSystemBrandingDefaults_MeetAA` now includes dark.
- The library's `palette-contrast.test.ts` runs the 24 pairs on `palette-dark.css` too.

Auth commit `feat(ui): one dark mode, driven by the theme (UIX-205)`. Library patch `06-UIX-205`. Existing tenants' `dark` row is refreshed by UIX-211 if unedited.
