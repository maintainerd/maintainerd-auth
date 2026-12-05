# UIX-204: Identity's `contrastColor()` divides by the wrong constant and picks near-black text on the brand blue (3.45:1)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (formula ported and evaluated) |
| Mode | Identity |
| Component | `web/identity/src/utils/branding.ts:209-229` (`contrastColor`), `:111-117` (`FOREGROUND_TOKEN_VARS`), `:411-412` |
| Standard | WCAG 2.2 AA 1.4.3; WCAG contrast formula (L1 + 0.05) / (L2 + 0.05) |
| Found | Frontend audit 2026-12-03 |

## Summary
Identity derives `--primary-foreground`, `--secondary-foreground`, `--accent-foreground`, `--sidebar-primary-foreground` and the top/side panel foregrounds from the branding colour. The "dark" contrast is computed as `(L + 0.05) / 0.007`. The correct divisor for `#0f172a` is `L(#0f172a) + 0.05 ≈ 0.0589`. The result is inflated about 8.4×, so the function returns `#0f172a` for almost every mid-tone colour, including the default brand blue.

## Evidence
`identity/src/utils/branding.ts:226-228`:
```ts
const whiteContrast = 1.05 / (luminance + 0.05)
const darkContrast = (luminance + 0.05) / 0.007
return whiteContrast >= darkContrast ? '#ffffff' : '#0f172a'
```
Evaluated (`contrast_check.py`, `identity_contrast_color`):

| Background | Picks | White | `#0f172a` |
|---|---|---|---|
| `#2563eb` (default primary) | `#0f172a` | **5.17** | 3.45 |
| `#1d4ed8` | `#0f172a` | **6.70** | 2.66 |
| `#dc2626` | `#0f172a` | **4.83** | 3.70 |
| `#64748b` | `#0f172a` | **4.76** | 3.75 |

The primary *button* survives only because the brand layer sets `--md-button-primary-text` from `components.primaryButton.textColor`. Everything else that reads `--primary-foreground` gets 3.45:1:
- the text-selection highlight in every input (`components/ui/input.tsx:11`, `selection:bg-primary selection:text-primary-foreground`);
- the primary button of any template without `components.primaryButton` (`index.css:658` falls back to `--primary-foreground`);
- the split-layout brand panel when no visual-panel foreground is set (`index.css:149,398`).

The library primitives that identity will adopt in UIX-210 (`Badge` default, the checkbox tick, the calendar's selected day) read it too. The console never computes it, so the same theme renders differently in the two apps (DESIGN-SYSTEM D5).

## Impact
Dark text on the brand blue fails AA and looks broken. Tenants with a custom primary get the same wrong pick.

## Root cause
The constant `0.007` looks like an approximation of `L(#0f172a)` without the `+ 0.05` flare term.

## Recommended fix
Compute both ratios with the real formula and pick the higher:
```ts
const DARK = 0.05 + relativeLuminance('#0f172a') // ≈ 0.0589
const whiteContrast = 1.05 / (luminance + 0.05)
const darkContrast = (luminance + 0.05) / DARK
```
Better: move one `readableOn(bg, candidates)` helper into `@maintainerd/ui` (`lib/contrast.ts`) and use it in both apps' branding appliers (UIX-210). That way the console also stops leaving `--primary-foreground` white on a light custom primary.

## Acceptance criteria
- [ ] `#2563eb`, `#1d4ed8`, `#dc2626`, `#64748b` → `#ffffff`; `#93c5fd`, `#fde68a`, `#ffffff` → `#0f172a`.
- [ ] The chosen colour is always the one with the higher real ratio.
- [ ] The console and identity produce the same `--primary-foreground` for the same branding.

## Tests to add
- `branding.test.ts`: a table test over the colours above, asserting the pick and that `ratio(pick, bg) >= ratio(other, bg)`.
- The shared helper (if moved): property test over random hex colours.

## Related
UIX-201, UIX-210; DESIGN-SYSTEM.md §1.2 D5.

## Fix 2026-12-03
Identity's `contrastColor()` is gone. Both apps (and `maintainerd-ui` `src/lib/contrast.ts`) now share `relativeLuminance`, `contrastRatio` and `readableOn(bg, candidates = ['#ffffff', '#0f172a'])`. It computes both ratios with the real WCAG formula and returns the higher one. Identity's `applyBranding` uses it for every derived foreground. The console's `consoleThemeVariablesFromBranding` now also derives `--primary-foreground` and `--sidebar-primary-foreground` from `colors.primary`, so the same theme gives the same foreground in both apps.

Results: `#2563eb`, `#1d4ed8`, `#dc2626`, `#64748b` → white; `#93c5fd`, `#fde68a`, `#ffffff` → `#0f172a`.

Tests: `contrast.test.ts` in the library (the table plus a 500-colour property test that the pick always has the higher ratio), identity `branding.test.ts` (table over `applyBranding`), and console `consoleTheme.test.ts` (same table).

Auth commit `fix(ui): readable primary foreground from the real WCAG formula (UIX-204)`. Library patch `02-UIX-204`. Owner follow-up: `readableOn` is not yet exported from the library's `src/index.ts`, because that file has the owner's uncommitted work. Add `export { readableOn, contrastRatio, relativeLuminance } from "./lib/contrast"` when it is committed.
