# Design system: balanced palette, component refinements, one loading language

Frontend audit 2026-12-03. Sources: `maintainerd-ui` (`@maintainerd/ui` 0.1.0, commit `8b6c5b6`), `maintainerd-auth/web/console`, `maintainerd-auth/web/identity`, and the runtime branding defaults in `maintainerd-auth/internal/shared/branding_theme_defaults.go`. For context only: `maintainerd/web/console` and `maintainerd-secret/web/console`.

Owner direction: keep the layout, typography, spacing and component shapes. Balance the colour so it reads as professional, and refine the components a little. This document is a **token swap plus targeted fixes**, not a redesign. Every value the owner chose that passes WCAG 2.2 AA is kept as it is.

Contrast numbers come from `contrast_check.py` in this folder (WCAG 2.x relative luminance, alpha composited over the real backdrop, OKLCH converted with Ottosson's matrices). Run `python3 -I contrast_check.py`. It exits non-zero if any proposed pair fails.

---

## 0. Verdict in one paragraph

The design itself is sound: flat 3px geometry, a cool-neutral page (`#f6f7f9`), white cards, a navy top bar (`#0f172a`) and one brand blue. What makes it read less professional is not the layout. It is five things:

1. **Semantic colour is not tokenized.** About 150 raw Tailwind hue classes (`emerald-500/600`, `green-600`, `amber-500/600`, `red-500/600`) sit in the page code. They come in 4 chromatic hues and 2 shade systems, and 9 of the 11 text uses fail AA.
2. **Two blues.** The CSS fallback is the Tailwind v4 `blue-600` (`#155dfc`), and the branding and the logo use `#2563eb`.
3. **Two unrelated dark palettes,** neither of them AA clean. One of them (`.dark`) is never switched on.
4. **Input borders and switch tracks at 1.44:1,** and a 50 % focus ring at 2.2:1.
5. **Seven light surface steps** between 1.07:1 and 1.21:1 against white. The eye cannot tell hover, selected, secondary and muted apart, so states feel mushy.

Fixing these five, plus the structural fixes in §6, gives the "enterprise" feel without touching a single layout.

---

## 1. Token inventory

### 1.1 The base palette is identical in three CSS copies

The 33 shadcn tokens are declared with **byte-identical values** in:

| Source | Light `:root` | Dark `.dark` | Tailwind bridge |
|---|---|---|---|
| `maintainerd-ui/src/styles/tokens/palette.css` | 10-43 | `palette-dark.css:3-35` | `tailwind-theme.css:11-49` |
| `console/src/index.css` | 50-83 | 85-117 | 6-44 |
| `identity/src/index.css` | 44-77 | 79-111 | 6-42 |
| `maintainerd/web/console/src/index.css` (context) | 50-83 | 85-117 | — |
| `maintainerd-secret/web/console/src/index.css` (context) | 50-83 | 85-117 | — |

That is five copies of one block. Values (light / dark):

| Token | Light | Dark (`.dark`) |
|---|---|---|
| `--background` | `#f6f7f9` | `oklch(0.129 0.042 264.695)` slate-950 |
| `--foreground` | `#1f252e` | `oklch(0.984 0.003 247.858)` slate-50 |
| `--card`, `--popover` | `#ffffff` | `oklch(0.208 0.042 264.695)` slate-900 |
| `--primary` | `oklch(0.546 0.245 262.881)` → renders `#155dfc` | `oklch(0.623 0.214 259.815)` → `#2b7fff`, outside sRGB |
| `--primary-foreground` | `oklch(0.985 0 0)` | same |
| `--secondary` / `-foreground` | `#eef1f5` / `#2d3748` | slate-800 / slate-50 |
| `--muted` / `-foreground` | `#f0f2f5` / `#647084` | slate-800 / slate-400 |
| `--accent` / `-foreground` | `#e9edf3` / `#1f2937` | slate-800 / slate-50 |
| `--destructive` | `oklch(0.577 0.245 27.325)` → `#e7000b`, outside sRGB | `oklch(0.704 0.191 22.216)`, outside sRGB |
| `--border` / `--input` | `#dce1e8` / `#d1d8e2` | white 10 % / white 15 % |
| `--ring` | = primary | = primary |
| `--sidebar*` | `#f6f7f9`, `#eef2f7`, `#cfd6e0` | slate-900/800, white 10 % |
| `--chart-1…5` | blue-600 → blue-200 | blue-500 → blue-100 |
| radius | `--radius: 3px`, `--radius-sm…xl: 3px` | — |

### 1.2 Where they actually diverge

The CSS is only the **pre-branding fallback**. Once the tenant's active branding loads, runtime values replace most tokens. That is where the three sources split.

| # | Divergence | Evidence |
|---|---|---|
| D1 | **Two brand blues.** CSS primary is Tailwind v4 blue-600 (`#155dfc`, chroma 0.245). The branding default and the logo are Tailwind v3 blue-600 `#2563eb` (chroma 0.215). Every cold load paints one blue, then repaints with the other. | `palette.css:18`, `console/src/index.css:58`, `identity/src/index.css:52` vs `branding_theme_defaults.go:25`, `themeTokens.ts:369`, `maintainerd-logo-light.svg` (`fill="#2563EB"`, `#1E40AF`) |
| D2 | **Two dark palettes.** `.dark` = Tailwind slate (hue 264.7, chroma 0.042). The seeded "dark" theme = GitHub-style `#0d1117` / `#171e2c` / Tailwind gray `#111827`, `#1f2937`. No code ever adds `.dark` (grep for `classList…dark`, `ThemeProvider`, `prefers-color-scheme`: 0 hits), so every `dark:` variant in the primitives is dead code. | `palette-dark.css:3-35`; `branding_theme_defaults.go:136-191` |
| D3 | **A third neutral family in autofill.** The dark autofill uses zinc (hue 285.8). | `console/src/index.css:157-159`, `identity/src/index.css:965,973`, `maintainerd-ui/src/styles/base/browser.css:27-29` |
| D4 | **`--input` mapped differently.** Console maps `colors.border` to `--border`/`--sidebar-border` only, so `--input` stays `#d1d8e2` even under the dark theme (11.6:1 glare on `#171e2c`). Identity maps `border` to `--input` too. | `console/src/lib/branding/consoleTheme.ts:27`; `identity/src/utils/branding.ts:97` |
| D5 | **`--primary-foreground`.** Console leaves it white. Identity computes it with `contrastColor()`, which has a wrong divisor and returns `#0f172a` for `#2563eb` (3.45:1). See UIX-204. | `identity/src/utils/branding.ts:209-229` |
| D6 | **Theme scope attribute.** UI and console use `html[data-console-theme="active"]`. Identity forks the whole brand layer under `html[data-identity-theme="active"]` with its own fallbacks (about 520 lines). | `maintainerd-ui/src/styles/brand/index.css:5`; `identity/src/index.css:453-976` |
| D7 | **Neutral drift in the runtime defaults.** 25 distinct neutral hexes from four families: custom cool grays (`#647084`, `#5b677a`, `#7b8797`), Untitled-UI gray (`#667085`), Tailwind slate (`#475569`, `#0f172a`, `#94a3b8`, `#cbd5e1`, `#f8fafc`), Tailwind gray (`#111827`, `#1f2937`, `#f9fafb`) and Chakra gray (`#2d3748`). OKLCH hue 247.8–265.8, chroma 0.002–0.040. | `themeTokens.ts:369-664`, `branding_theme_defaults.go:25-191` |
| D8 | **Two reds.** Destructive button `#dc2626` (v3 red-600); CSS `--destructive` `#e7000b` (v4 red-600); field errors `text-red-500` (v4, 3.82:1). | `branding_theme_defaults.go:183`, `themeTokens.ts:506`; `palette.css:26`; `console/src/components/inputs/FormScopeField.tsx:102,112` |
| D9 | **Status dots are Tailwind v4 500s.** `#00bc7d`, `#f0b100`, `#fb2c36`, plus `bg-emerald/amber/red-500` again in `StatusBadge.tsx`. | `branding_theme_defaults.go:235-238`, `themeTokens.ts:668-671`, `console/src/components/badges/StatusBadge.tsx:9-13` |
| D10 | **Radius drift.** Everything is 3px except: seeded alert `0.5rem`, Badge `rounded-full`, Checkbox `rounded` (Tailwind default, not mapped), Dialog close `rounded-xs`, react-toastify 6px. | `branding_theme_defaults.go:196`; `maintainerd-ui/src/components/ui/badge.tsx:8`, `checkbox.tsx`, `dialog.tsx` |
| D11 | **Toasts ignore the theme.** `theme="light"` is hard-coded, so toasts use react-toastify's own green `#07bc0c`, red `#e74c3c`, yellow `#f1c40f` and blue `#3498db`, with 6px radius. `styles/README.md` still says Sonner. | `console/src/App.tsx:191-202`, `identity/src/App.tsx:129-140`, `console/src/styles/README.md:17` |
| D12 | **Three palette copies in the backend and console.** `shared/branding_theme_defaults.go`; a seeder copy in `setup/seeder/015_branding.go:36-412` (its `default` is unused, while `light`/`dark` feed the legacy-rename path and have already drifted: there are no `TopSearch*` fields); and `themeTokens.ts` `DEFAULT_TOKENS`. | as named |
| D13 | **Existing tenants never get new defaults.** `SeedBranding` skips system themes it finds by name, so changing the Go defaults changes only new tenants. System themes are also admin-editable (name excepted) and restorable, so a refresh must skip edited rows. | `setup/seeder/015_branding.go:460-471`; `internal/branding/service_branding.go:266,478-491` |

---

## 2. Colour analysis

### 2.1 Contrast today (pairs the components actually render)

**Current light.** 16 of 34 pairs fail (15 if the decorative card border is excused).

| Pair | Ratio | Need | |
|---|---|---|---|
| foreground `#1f252e` / background `#f6f7f9` | 14.38 | 4.5 | pass |
| muted-foreground `#647084` / card | 5.01 | 4.5 | pass |
| muted-foreground / muted `#f0f2f5` | 4.47 | 4.5 | **fail** |
| muted-foreground / accent `#e9edf3` (hover row, menu focus) | 4.26 | 4.5 | **fail** |
| white / primary `#2563eb` | 5.17 | 4.5 | pass |
| white / unbranded primary hover `bg-primary/90` | 4.32 | 4.5 | **fail** |
| `text-red-500` field errors / card | 3.82 | 4.5 | **fail** |
| input border `#d1d8e2` / card | 1.44 | 3 | **fail** |
| switch off `#d1d8e2` / card; thumb `#f6f7f9` / track | 1.44; 1.34 | 3 | **fail** |
| focus ring `ring-ring/50` / card; / background | 2.20; 2.14 | 3 | **fail** |
| status dot positive `#00bc7d`; in-progress `#f0b100` / badge bg | 2.31; 1.78 | 3 | **fail** |
| `text-emerald-600` / card; / `emerald-500/10` tint | 3.67; 3.33 | 4.5 | **fail** |
| `text-amber-600` / card; / `amber-500/10` tint | 3.19; 2.96 | 4.5 | **fail** |
| `text-green-600` / card | 3.22 | 4.5 | **fail** |
| top-panel text `#cbd5e1` / control on `#0f172a` | 10.57 | 4.5 | pass |

**Current dark, seeded "dark" theme** (what users actually see). 5 of 14 fail.

| Pair | Ratio | Need | |
|---|---|---|---|
| white / primary `#3b82f6` (primary buttons) | 3.68 | 4.5 | **fail** |
| border `#1f2937` / card `#171e2c` | 1.14 | — | invisible |
| input border `#334155` / card; switch off | 1.61 | 3 | **fail** |
| `text-destructive` (light value kept) / card | 3.50 | 4.5 | **fail** |
| text `#f1f5f9`, muted `#94a3b8` / card | 15.23, 6.51 | 4.5 | pass |

**Current `.dark` CSS** (dormant). `primary-foreground / primary` 3.60 fails, and the 10 % / 15 % white borders are 1.32 / 1.56.

### 2.2 What makes it read as unprofessional

| Symptom | Evidence | Why it matters |
|---|---|---|
| **Too many hues, no semantic layer** | Console: red ×31, emerald ×25, amber ×24, slate ×13, blue ×8, indigo ×3. Identity: emerald ×38, amber ×17, red ×5, green ×3. Plus 4 toastify hues. `green-600` and `emerald-600` are both used for "success" (`identity/src/pages/account/phone/VerifyPhonePage.tsx`, `oauth/consent/OAuthConsentPage.tsx` vs everything else). | Enterprise UIs (GitHub Primer, Atlassian) use one success, one warning, one danger and one info, each with three roles (fill, subtle surface, text). Here every page picks its own shade and opacity (`/5`, `/10`, `/30`, `/40`). |
| **Oversaturation** | CSS primary chroma 0.245 and destructive 0.245 sit at or past the sRGB edge (`#155dfc`, `#e7000b`). Status dots are v4 500s at chroma ~0.17–0.24. | Neon fills read "consumer". The logo's own blue (`#2563eb`, chroma 0.215) is calmer, and it is the brand. |
| **Inconsistent neutrals** | D7: 25 neutral hexes, 4 families, hue spread of 18°. | Grays from different systems sit side by side (`#667085` labels next to `#647084` icons next to `#475569` items). Each one is close, but together they look slightly off, which is the classic "AI slop" tell. |
| **Weak surface hierarchy** | Against white: background 1.07, muted 1.12, secondary 1.13, sidebar hover 1.13, accent 1.17, selected 1.21. Unbranded `secondary` hover (`bg-secondary/80`) changes the surface by 1.011:1. Table header bg = row hover bg = `#f6f7f9`, and header text = body text (`themeTokens.ts:530-543`). | States are not distinguishable, and tables have no header hierarchy. |
| **Poor semantic mapping** | Warning text uses `amber-600` (2.96:1 on its own tint). "Pending/in-progress" uses yellow `#f0b100` (1.78:1). `info` does not exist, so notices borrow `blue-50/200` (`UserProfiles.tsx`) or `indigo`. | Meaning is carried by an unreadable colour. |
| **Dark-mode issues** | D2, D4. Light-only literals render in the dark theme: `bg-amber-50 … text-amber-950` (`ClientCredentials.tsx:141`), `bg-amber-50` (`identity/.../ErasurePage.tsx`), and toasts are forced `light`. White on `#3b82f6` is 3.68. | The dark theme looks like a recolour, not a mode. |
| **Focus and error states vanish under branding** | The brand layer forces `border-color: var(--md-input-border) !important` on every input, select trigger and textarea, so `focus-visible:border-ring` and `aria-invalid:border-destructive` never show. The only focus cue left is a 2.2:1 half-alpha ring. See UIX-203. | WCAG 2.4.7, 1.4.11, 3.3.1. |

---

## 3. Proposed palette

Brand hue identity: **263°** (logo `#2563EB` = oklch 0.546 0.215 262.9; logo shade `#1E40AF` = oklch 0.424 0.181 265.6; logo dark ground `#0b1220`). The scale is built around the logo's two blues, so the UI and the mark finally match.

Rules:
- **one** chromatic brand hue;
- neutrals at hue 255–265, with chroma ≤ 0.04 rising slightly toward the dark end (the owner's existing "slight cool cast");
- semantic colours are **not tenant-brandable** (an accessibility guarantee), and `info` reuses the brand hue, so the product shows 4 hues in total: blue, green, amber, red;
- every surface step is ≥ 1.04:1 from its neighbour.

### 3.1 Neutral scale (light)

Bold = the owner's value, kept.

| Step | OKLCH | Hex | vs white | Role |
|---|---|---|---|---|
| n0 | oklch(1 0 0) | **`#ffffff`** | 1.00 | card, popover, input fill |
| n25 | oklch(0.976 0.003 264.5) | **`#f6f7f9`** | 1.07 | page background, sidebar, table header, row hover |
| n50 | oklch(0.960 0.005 258.3) | **`#f0f2f5`** | 1.12 | muted, secondary (merged), skeleton |
| n100 | oklch(0.945 0.009 258.3) | **`#e9edf3`** | 1.17 | accent: hover of ghost/outline/menu items |
| n150 | oklch(0.935 0.013 255.5) | **`#e4eaf2`** | 1.21 | selected (active nav item) |
| n200 | oklch(0.908 0.011 256.7) | **`#dce1e8`** | 1.31 | border (cards, dividers; decorative) |
| n300 | oklch(0.874 0.016 257.2) | **`#cfd6e0`** | 1.46 | strong border (sidebar edge, table outer) |
| n400 | oklch(0.634 0.022 260.2) | `#838b98` | 3.44 | **switch track off** (new); input borders until UIX-327 |
| n500 | oklch(0.619 0.028 255.6) | **`#7b8797`** | 3.65 | icons, chevrons, neutral status dot |
| n600 | oklch(0.504 0.030 259.0) | `#5a6576` | 5.90 | muted-foreground (new; replaces `#647084`, `#667085`, `#5b677a`) |
| n700 | oklch(0.446 0.037 257.3) | **`#475569`** | 7.58 | sidebar item text |
| n800 | oklch(0.335 0.033 260.9) | **`#2d3748`** | 11.99 | secondary-foreground, icon hover |
| n900 | oklch(0.263 0.019 258.4) | **`#1f252e`** | 15.41 | foreground (replaces `#111827`, `#1f2937` too) |
| n950 | oklch(0.208 0.040 265.8) | **`#0f172a`** | 17.85 | top panel ("chrome") |

Only **two** neutral values are new: n400 and n600. `#e9edf3` and `#eef1f5` (secondary) were 1.133 vs 1.122; secondary merges into n50.

### 3.2 Brand scale (hue 262–266, chroma restrained in the tints)

| Step | OKLCH | Hex | White on it | Role |
|---|---|---|---|---|
| b50 | oklch(0.969 0.014 264.5) | `#f0f5ff` | — | info/primary subtle surface |
| b100 | oklch(0.935 0.030 262.5) | `#dfeafe` | — | selected row tint (optional) |
| b200 | oklch(0.876 0.059 261.9) | `#c1d7fe` | — | chart-5 |
| b300 | oklch(0.800 0.100 262.4) | `#9bbeff` | — | chart-4, dark hover |
| b400 | oklch(0.721 0.130 261.7) | `#77a4f6` | 2.49 | **dark-mode primary**, chart-3 |
| b500 | oklch(0.629 0.180 262.1) | `#4983f4` | 3.60 | chart-2 only (never behind text) |
| **b600** | oklch(0.546 0.215 262.9) | **`#2563eb`** | 5.17 | **primary**, ring, link, chart-1 = logo |
| b700 | oklch(0.488 0.217 264.4) | **`#1d4ed8`** | 6.70 | primary hover (kept) |
| b800 | oklch(0.424 0.181 265.6) | **`#1e40af`** | 8.72 | primary active (pressed) = logo shade |
| b900 | oklch(0.330 0.110 265.2) | `#19306d` | 12.46 | info text on b50 (dark text) |
| b950 | oklch(0.183 0.031 263.4) | **`#0b1220`** | 18.72 | dark-mode primary-foreground = logo ground |

### 3.3 Semantic colours

Each has three roles: `-solid` (dots, icons, fills), `-subtle` (alert or notice surface) and `-text` (copy on card or on subtle).

| Token | Light OKLCH | Light hex | Dark OKLCH | Dark hex |
|---|---|---|---|---|
| `--success` | oklch(0.60 0.12 160) | `#2b9667` | oklch(0.70 0.12 160) | `#50b584` |
| `--success-subtle` | oklch(0.965 0.02 160) | `#e9f8ef` | oklch(0.27 0.04 160) | `#132c20` |
| `--success-text` | oklch(0.46 0.09 160) | `#1d6746` | oklch(0.78 0.11 160) | `#73cd9f` |
| `--warning` | oklch(0.65 0.135 62) | `#c97a26` | oklch(0.80 0.13 80) | `#e9b452` |
| `--warning-subtle` | oklch(0.97 0.03 85) | `#fef4df` | oklch(0.28 0.04 75) | `#342611` |
| `--warning-text` | oklch(0.48 0.10 60) | `#864e18` | oklch(0.83 0.12 80) | `#f0be67` |
| `--destructive` (danger solid) | oklch(0.545 0.19 27) | `#c72e2b` | oklch(0.70 0.15 25) | `#ed756e` |
| `--destructive-hover` | oklch(0.48 0.17 27) | `#a92321` | oklch(0.75 0.13 25) | `#f58b84` |
| `--destructive-foreground` | white | `#ffffff` | oklch(0.18 0.03 25) | `#1d0c0b` |
| `--destructive-subtle` | oklch(0.97 0.013 20) | `#fef2f1` | oklch(0.28 0.06 25) | `#421c19` |
| `--destructive-text` | oklch(0.51 0.18 27) | `#b72725` | oklch(0.76 0.13 25) | `#f98f87` |
| `--info` | = primary | `#2563eb` | = primary | `#77a4f6` |
| `--info-subtle` | oklch(0.966 0.015 260.7) | `#eef4fe` | oklch(0.28 0.05 262) | `#1b2942` |
| `--info-text` | oklch(0.45 0.17 264) | `#224bb2` | oklch(0.82 0.08 262) | `#a8c5f9` |

Status dots: positive → `--success`, in-progress/pending → `--warning`, negative → `--destructive`, neutral → n500.

### 3.4 Surfaces, borders, ring, focus (light and dark)

| Token | Light | Dark (one dark palette, replaces both D2 sets) |
|---|---|---|
| `--background` | `#f6f7f9` | `#0d1117` oklch(0.176 0.014 258.4) (kept from the seeded dark theme) |
| `--card` | `#ffffff` | `#151a21` oklch(0.215 0.016 258) (was `#171e2c`, chroma 0.029) |
| `--popover` | `#ffffff` | `#1c2128` oklch(0.245 0.016 258) (raised one step) |
| `--foreground` | `#1f252e` | `#edf0f4` oklch(0.955 0.006 255) |
| `--muted` / `--secondary` | `#f0f2f5` | `#20262d` / `#22272e` |
| `--muted-foreground` | `#5a6576` | `#9ca5b3` oklch(0.72 0.022 257) |
| `--secondary-foreground` | `#2d3748` | `#e5e8ec` |
| `--accent` (hover) | `#e9edf3` | `#262c34` oklch(0.29 0.017 258) |
| `--accent-foreground` | `#1f252e` | `#edf0f4` |
| `--selected` (new; active nav) | `#e4eaf2` | `#283040` oklch(0.31 0.03 262) |
| `--border` | `#dce1e8` | `#2e333b` oklch(0.32 0.015 258) |
| `--border-strong` (new) | `#cfd6e0` | `#3b4048` |
| `--input` | `#d1d8e2` (UIX-327; `#838b98` under `prefers-contrast: more`) | `#3b4048` (UIX-327) |
| `--primary` | `#2563eb` | `#77a4f6` (b400) |
| `--primary-hover` (new) | `#1d4ed8` | `#8eb4fb` |
| `--primary-active` (new) | `#1e40af` | `#6593eb` |
| `--primary-foreground` | `#ffffff` | `#091121` (≈ logo `#0b1220`) |
| `--ring` | `#2563eb`, **full alpha**, 2px + 2px offset | `#77a4f6` |
| chrome (top panel) | `#0f172a` / text `#ffffff` / controls `#cbd5e1` on white 5 % (kept) | `#10141a` / `#edf0f4` / `#a6afbb` |
| shadow-sm / md / lg | see §4.6 | border + `0 0 0 1px` (shadows do not read on dark) |

Dark primary uses the Material 3 pattern: a light tonal fill with dark text. That is the only way **one** `--primary` token can serve both as a button fill (AA with its foreground) and as link text on a dark card. The alternative is to keep a white-on-`#2563eb` button in dark mode and add a `--link` token, but that needs 38 `text-primary` call sites edited. The owner decides; the default here is the token-swap option.

### 3.5 Contrast of every proposed pair (all pass)

Light: 45/45 pass. Dark: 45/45 pass. Full tables: `python3 -I contrast_check.py`. Key rows:

| Pair | Light | Dark |
|---|---|---|
| foreground / background | 14.38 | 16.61 |
| foreground / card | 15.41 | 15.37 |
| foreground / selected | 12.74 | 11.55 |
| muted-foreground / background · card · muted · accent · selected | 5.47 · 5.87 · 5.23 · 4.99 · 4.85 | 7.64 · 7.07 · 6.17 · 5.69 · 5.31 |
| secondary-foreground / secondary | 10.69 | 12.26 |
| primary-foreground / primary · hover · active | 5.17 · 6.70 · 8.72 | 7.53 · 9.04 · 6.22 |
| primary as link / card · background | 5.17 · 4.82 | 7.00 · 7.56 |
| destructive-foreground / destructive · hover | 5.46 · 7.14 | 6.63 · 8.05 |
| destructive-text / card · subtle | 6.31 · 5.76 | 7.73 · 6.59 |
| success-text / card · subtle | 6.80 · 6.19 | 9.16 · 7.76 |
| warning-text / card · subtle | 6.74 · 6.18 | 10.27 · 8.60 |
| info-text / info-subtle | 6.98 | 8.37 |
| status dots success · warning · danger · neutral / badge bg (3:1) | 3.47 · 3.13 · 5.09 · 3.40 | 7.47 · 10.01 · 6.63 · 6.09 |
| input border / card · background (3:1) | 3.43 · 3.20 | 3.32 · 3.59 |
| switch thumb / track off (3:1) | 3.43 | 3.32 |
| ring / card · background · popover (3:1) | 5.17 · 4.82 · 5.17 | 7.00 · 7.56 · 6.48 |
| chrome text / top panel; control text / control | 17.85; 10.57 | 16.20; 7.36 |
| border / card (decorative, kept visible) | 1.31 | 1.38 |

**Reversed by the owner on 2026-12-26 (UIX-327): input and outline-button borders are `#d1d8e2` again.** The original text: the one visible change the owner will notice is **n400 input borders** (`#d1d8e2` → `#838b98`). WCAG 1.4.11 requires the boundary of a text field to reach 3:1, and the GOV.UK and Atlassian design systems do the same. If the owner wants the lighter look, the AA-conformant fallback is to keep `#d1d8e2` for the resting border and give the input a 1px n400 **bottom** edge. That decision belongs in UIX-201.

### 3.6 Token mapping: current → new (the swap)

**CSS tokens** (`@maintainerd/ui` `palette.css` / `palette-dark.css`; the app copies go away in UIX-210):

| Token | Light now → new | Dark now → new |
|---|---|---|
| `--background` | `#f6f7f9` → keep | slate-950 → `#0d1117` |
| `--foreground`, `--card-foreground`, `--popover-foreground` | `#1f252e` → keep | slate-50 → `#edf0f4` |
| `--card` | `#fff` → keep | slate-900 → `#151a21` |
| `--popover` | `#fff` → keep | slate-900 → `#1c2128` |
| `--primary` | `oklch(0.546 0.245 262.881)` → `#2563eb` | blue-500 → `#77a4f6` |
| `--primary-foreground` | `oklch(0.985 0 0)` → `#ffffff` | → `#091121` |
| `--secondary` | `#eef1f5` → `#f0f2f5` | slate-800 → `#22272e` |
| `--secondary-foreground` | `#2d3748` → keep | → `#e5e8ec` |
| `--muted` | `#f0f2f5` → keep | slate-800 → `#20262d` |
| `--muted-foreground` | `#647084` → `#5a6576` | slate-400 → `#9ca5b3` |
| `--accent` | `#e9edf3` → keep | slate-800 → `#262c34` |
| `--accent-foreground` | `#1f2937` → `#1f252e` | → `#edf0f4` |
| `--destructive` | `oklch(0.577 0.245 27.325)` → `#c72e2b` | → `#ed756e` |
| `--border` | `#dce1e8` → keep | white 10 % → `#2e333b` |
| `--input` | `#d1d8e2` → `#838b98` | white 15 % → `#656c78` |
| `--ring`, `--sidebar-ring` | = primary (now `#2563eb`) | = primary |
| `--sidebar` | `#f6f7f9` → keep | → `#0d1117` |
| `--sidebar-accent` | `#eef2f7` → `#e9edf3` (= accent) | → `#262c34` |
| `--sidebar-border` | `#cfd6e0` → keep (= border-strong) | → `#3b4048` |
| `--chart-1…5` | b600, b500, b400, b300, b200 | b400, b300, b200, b100, b50 |
| **new** `--selected`, `--border-strong`, `--primary-hover`, `--primary-active`, `--destructive-hover`, `--destructive-foreground`, `--destructive-subtle`, `--destructive-text`, `--success{,-subtle,-text}`, `--warning{,-subtle,-text}`, `--info{,-subtle,-text}` | §3.3 / §3.4 | §3.3 / §3.4 |

Add the new names to `tailwind-theme.css` (`--color-success: var(--success)` and so on), so `bg-success-subtle text-success-text` works.

**Runtime branding defaults** (`branding_theme_defaults.go` `themePalette`, and the same keys in `themeTokens.ts` `DEFAULT_TOKENS`):

| Field | default (light) now → new | "light" preset | "dark" preset now → new |
|---|---|---|---|
| Primary / PrimaryHover | `#2563eb` / `#1d4ed8` keep | keep | `#3b82f6`/`#2563eb` → `#77a4f6`/`#8eb4fb` |
| Secondary | `#eef1f5` → `#f0f2f5` | same | `#1f2937` → `#22272e` |
| Accent | keep `#e9edf3` | keep | `#1f2a3a` → `#262c34` |
| AppBackground | keep | `#f8fafc` → `#f6f7f9` | keep `#0d1117` |
| CardBackground | keep | keep | `#171e2c` → `#151a21` |
| TextPrimary | keep `#1f252e` | `#0f172a` → `#1f252e` | `#f1f5f9` → `#edf0f4` |
| TextMuted, SideItemIcon | `#647084` → `#5a6576` | `#64748b` → `#5a6576` | `#94a3b8` → `#9ca5b3` |
| SideSectionText | `#667085` → `#5a6576` | same | `#94a3b8` → `#9ca5b3` |
| SideSubItemText | `#5b677a` → `#5a6576` | same | `#cbd5e1` → `#9ca5b3` |
| SideItemText | keep `#475569` | keep | `#cbd5e1` keep |
| SideItemHoverText, SideItemActiveText | `#111827` → `#1f252e` | same | `#f8fafc` → `#edf0f4` |
| SideItemHover | `#edf1f6` → `#e9edf3` | same | `#172033` → `#262c34` |
| SideItemActiveBg | keep `#e4eaf2` | keep | `#1f2a3a` → `#283040` |
| SideChevron | keep `#7b8797` | keep | `#94a3b8` → `#8b939f` |
| Border / AuthFormBorder | keep `#dce1e8` | `#e2e8f0` → `#dce1e8` | `#1f2937` → `#2e333b` |
| InputBorder | `#d1d8e2` → `#838b98` | `#cbd5e1` → `#838b98` | `#334155` → `#656c78` |
| SwitchThumbColor | `#f6f7f9` → `#ffffff` | → `#ffffff` | `#cbd5e1` → `#edf0f4` |
| destructiveButton | `#dc2626`/`#b91c1c` → `#c72e2b`/`#a92321` | same | → `#ed756e`/`#f58b84`, text `#1d0c0b` |
| tableHeader textColor | TextPrimary → TextMuted (§4.5) | same | same |
| alert borderRadius | `0.5rem` → `3px` | same | same |
| badge dots | `#00bc7d`/`#f0b100`/`#fb2c36`/`#647084` → `#2b9667`/`#c97a26`/`#c72e2b`/`#7b8797` | same | `#50b584`/`#e9b452`/`#ed756e`/`#8b939f` |
| card hover (`themeTokens.ts:603`) | `#f9fafb` → `#f6f7f9` | | |
| input hover (`themeTokens.ts:617`) | `#f8fafc` → `#f6f7f9` | | |

Top panel, auth visual panel, decorative and shadow values are unchanged.

**Hard-coded classes → semantic utilities** (UIX-202, mechanical):

| Now | New |
|---|---|
| `text-emerald-600`, `text-green-600`, `text-emerald-700`, `text-emerald-400` | `text-success-text` |
| `bg-emerald-500/10` (+ `border-emerald-500/30`) | `bg-success-subtle` (+ `border-success/30`) |
| `bg-emerald-500` (dots) | `bg-success` |
| `text-amber-600/700/800`, `text-amber-950` | `text-warning-text` |
| `bg-amber-50`, `bg-amber-100`, `bg-amber-500/5`, `bg-amber-500/10` | `bg-warning-subtle` |
| `border-amber-200`, `border-amber-500/30/40` | `border-warning/30` |
| `bg-amber-500` | `bg-warning` |
| `text-red-500`, `text-red-600` | `text-destructive-text` |
| `border-red-500`, `ring-red-500/20` | `border-destructive`, `ring-destructive/30` |
| `bg-red-50`; `bg-red-500` (dots) | `bg-destructive-subtle`; `bg-destructive` |
| `bg-blue-50 border-blue-200` (`UserProfiles.tsx`) | `bg-info-subtle border-info/30` |
| `text-slate-300/400`, `bg-slate-700`, `border-slate-700` (top nav, `AppTopNav.tsx`, `TenantSwitcher.tsx`) | `--md-top-*` tokens (chrome); these bypass branding today |

---

## 4. Component refinements (before → after)

Small and high-value only. Shapes, sizes and spacing stay as they are.

### 4.1 States

| Component | Before | After |
|---|---|---|
| Button `default` hover | `hover:bg-primary/90`: lightens, and white text drops to 4.32:1. Branded hover darkens to `#1d4ed8`. The two disagree. | `hover:bg-primary-hover active:bg-primary-active` (darkens, 6.70 / 8.72). Brand layer adds `:active { background: var(--md-button-primary-active, var(--primary-active)) }`. |
| Button `secondary` hover | `hover:bg-secondary/80`: a 1.011:1 change, invisible. | `hover:bg-accent active:bg-selected`. |
| Button `outline`/`ghost` | hover `bg-accent`, no active state | add `active:bg-selected`. |
| Button `destructive` | `bg-destructive text-white hover:bg-destructive/90`, `dark:bg-destructive/60` | `bg-destructive text-destructive-foreground hover:bg-destructive-hover active:brightness-95`; drop `dark:bg-destructive/60`. |
| Focus (all controls) | `focus-visible:ring-ring/50 ring-[3px]` (2.20:1), and the border change is cancelled by the brand `!important` (UIX-203) | `focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background` (5.17:1, never covered). Global `* { outline-ring/50 }` → `outline-ring`. |
| Invalid input | `aria-invalid:border-destructive`, overridden by branding; apps add `border-red-500` (also overridden) | Brand layer: `[aria-invalid="true"] { border-color: var(--destructive) !important }`, plus the message in `text-destructive-text` with an icon. |
| Disabled | `disabled:opacity-50` everywhere; the branded `!important` bg stays at full opacity behind it | Keep `opacity-50` and add `cursor-not-allowed`. Brand layer must not set `opacity`. Exempt from contrast (WCAG 1.4.3). |
| Menu/select item focus | `bg-accent` | unchanged (now 4.99:1 for muted text on it). |
| Table row hover | `#f6f7f9`, same as the header | unchanged colour; the header changes instead (§4.5). |

### 4.2 Radius consistency (3px everywhere except true pills)

| Before | After |
|---|---|
| Seeded alert radius `0.5rem` (`branding_theme_defaults.go:196`) | `3px` |
| `Badge` `rounded-full`, while the status badge brand rule uses 3px | `rounded-[var(--radius)]`: one badge shape. Avatars and switch tracks stay `rounded-full`. |
| `Checkbox` `rounded` (Tailwind's unmapped 0.25rem = 4.25px at the 17px root) | `rounded-sm` (3px) |
| Dialog/Sheet close `rounded-xs` (2.1px) | `rounded-sm` |
| react-toastify 6px | `--toastify-toast-bd-radius: var(--radius)` |
| `tailwind-theme.css` maps sm…xl only | also map `--radius-xs: 3px` and `--radius: 3px`, so stray utilities cannot drift. |

### 4.3 Input and button parity

Already good: button `h-10` = input `h-10` = select `h-10`, and the sm sizes are `h-9`. Keep. Two fixes:
- Textarea uses `px-3`; input uses `px-3.5`. Make both `px-3.5`.
- Select trigger and input share the brand rule, but the textarea does not get the hover. Add `[data-slot="textarea"]:hover` to the input hover selector.

### 4.4 Density

Keep the 17px root and the current paddings. Add **one** opt-in density for data-heavy tables: `data-density="compact"` on `[data-slot="table"]` sets the cell `py` to 0.375rem (from 0.5rem) and the row height to 2.25rem. No other density modes.

### 4.5 Table readability

| Before | After |
|---|---|
| Header text = body text (`#1f252e`, `text-sm font-medium`), header bg = row-hover bg | Header: `text-muted-foreground` (5.51:1 on n25), `text-[0.8125rem] font-medium`, `border-b border-border-strong`. Body stays `text-sm text-foreground`. |
| Numbers misalign | `[data-slot="table-cell"][data-numeric] { font-variant-numeric: tabular-nums; text-align: right }` |
| Row hover only | add `[data-state="selected"] { background: var(--selected) }` (Radix pattern; the console already selects rows) |
| `--md-table-header-text` defaults to TextPrimary | defaults to TextMuted |

### 4.6 Shadow scale (three levels, one place)

There are six ad-hoc shadows today (`shadow-xs` card, `shadow-md` popover, `shadow-lg` dialog, the seeded auth shadow, identity `0 24px 80px -42px …`, toastify).

| Token | Light | Use |
|---|---|---|
| `--md-shadow-sm` | `0 1px 2px rgb(15 23 42 / 0.05)` | card, input, table shell |
| `--md-shadow-md` | `0 4px 12px -2px rgb(15 23 42 / 0.10), 0 2px 4px -2px rgb(15 23 42 / 0.06)` | popover, dropdown, select, tooltip, toast |
| `--md-shadow-lg` | `0 1px 2px rgb(15 23 42 / 0.04), 0 16px 40px -20px rgb(15 23 42 / 0.25)` (the owner's seeded auth shadow, promoted) | dialog, sheet, auth card |
| dark | `0 0 0 1px var(--border)` plus the light value at 2× alpha | all three |

### 4.7 Loading skeleton style

| Before | After |
|---|---|
| Console `Skeleton` = `bg-accent animate-pulse rounded-md` (1.175:1 on card) | `bg-muted rounded-sm motion-safe:animate-pulse` (1.12:1 on card, 1.05 on background), `aria-hidden`. |
| Identity hand-rolls `animate-pulse rounded bg-muted / rounded-xl / rounded-lg` divs in 3 pages (`MFAPage.tsx:260-270`, `MfaShell.tsx:63-65`, `RegisterForm.tsx:138-141`) | Use the shared `Skeleton` and the `ListSkeleton` / `FormSkeleton` patterns in §5. |
| No reduced-motion handling | `motion-safe:` on pulse and spin. |

### 4.8 Toasts

| Before | After |
|---|---|
| `theme="light"` hard-coded; toastify palette (`#07bc0c`, `#e74c3c`, `#f1c40f`, `#3498db`); 6px; 14px text; `#757575` body (4.61) | `@maintainerd/ui` ships `toast.css` that maps toastify variables to tokens: `--toastify-color-light: var(--popover)`, `--toastify-text-color-light: var(--foreground)`, `--toastify-color-success: var(--success)`, `-error: var(--destructive)`, `-warning: var(--warning)`, `-info: var(--info)`, `--toastify-toast-bd-radius: var(--radius)`, `--toastify-toast-shadow: var(--md-shadow-md)`, `--toastify-font-family: inherit`. A 1px `border` plus a 3px left accent in the semantic `-solid` colour; text stays foreground. `theme` follows the active mode. |
| Two identical `ToastContainer` configs (`App.tsx` ×2) | `@maintainerd/ui` exports `<Toaster />` with those props. `styles/README.md` stops saying Sonner. |

### 4.9 Small extras worth doing in the same pass

- Upstream identity's dialog fix (`max-h-[calc(100dvh-2rem)] overflow-y-auto`, `identity/src/components/ui/dialog.tsx:61`) into `@maintainerd/ui` dialog. Console and UI dialogs overflow on short viewports.
- `color-scheme: light` / `dark` on `<html>`, so native scrollbars, date pickers and autofill follow the mode. This also removes the zinc autofill hack (D3).

---

## 5. One loading language

Today the two apps "look like different apps" while loading: the console shows a flat `bg-background` splash with a 56px icon and no `role=status`; identity shows the auth gradient with the default icon and `role=status`. Before JS runs, both show a blank white page on a `#f6f7f9` app. The only `Suspense` is at the root (`console/src/App.tsx:92`, `identity/src/App.tsx:66`), so a lazy route inside the shell either swaps the whole shell for the full-screen splash, or (under React Router 7's transition) leaves the old page on screen with no feedback at all. Busy buttons spin arbitrary icons (`Link2` in `ConnectClientDialog.tsx:192`, `Plus` in `AssignRegistrationFlowRolesDialog.tsx:212`), and `FormSubmitButton` prints "Saveing Changes..." (UIX-207).

**Four tiers. `@maintainerd/ui` owns all of them; apps pass only text and branding.**

| Tier | When | Visual | Owner component |
|---|---|---|---|
| 1. **Boot** | Before JS, then during bootstrap (auth, tenant, branding) | **Pre-JS:** inline in `index.html`: `<html style="background:#f6f7f9">` plus a centred 48px static logo (the SVG inlined, 1 KB) and no text, so there is no white flash and no layout jump. **Post-JS:** `<AppSplash>` renders the **same** centred lockup at the same position, plus one line under it: a 16px spinner and `message…` in `text-sm text-muted-foreground`. `role="status" aria-live="polite"`. The page background is `--md-auth-page-bg` in both apps (the console's flat background equals it by default). Minimum display 300 ms, and no splash at all if ready within 150 ms (avoids the flash). | `AppSplash` (`@maintainerd/ui`), replacing both `AppLoadingScreen`s and all three `BrandLockup`s |
| 2. **Route** | Lazy route chunk or a page's first query, inside an existing shell | The shell **stays**. A 2px indeterminate bar in `--primary` at the top of the content area (under the top panel), shown after 150 ms, plus the page's own skeleton. Each layout gets a `<Suspense fallback={<RouteProgress />}>` around its `<Outlet />`. The root `Suspense` keeps `AppSplash` only for the first paint. | `RouteProgress` |
| 3. **Section** | A card, table, list or tab loading on its own | Skeletons that mirror the final layout: `TableSkeleton rows={5}` (header bar plus rows at the real row height), `ListSkeleton`, `FormSkeleton fields={n}`, `DetailHeaderSkeleton`. All use `Skeleton` from §4.7. Never a spinner in a section. Never a blank card. | `Skeleton`, plus the four patterns (move `console/src/components/details/ListSkeleton.tsx` up) |
| 4. **Inline busy** | A button or control action in flight | `<Button loading>` prop: keeps the label, keeps the button width (`min-width` locked on press), swaps the leading icon for `Loader2` 16px, sets `aria-busy="true"` and `disabled`. The label changes only when the caller passes `loadingText`. No derived "-ing" text. Ellipsis is always the single character `…`. | `Button` (`loading`, `loadingText` props); `FormSubmitButton` becomes a 3-line wrapper or is removed |

Copy rules: present participle plus `…` ("Signing in…", "Saving…"). Sentence case. One line. No "Please wait".

Motion: `motion-safe:animate-spin`. Under `prefers-reduced-motion` the spinner becomes a static dot and the bar becomes a static 30 % segment.

---

## 6. Ownership: how both apps consume `@maintainerd/ui`

**Today.** Neither app depends on `@maintainerd/ui` (`grep @maintainerd/ui web/*/package.json`: none). The console has 24 primitive copies, 20 of them differing from the library by the import path only (`@/lib/utils` vs `../../lib/utils`); `sidebar.tsx` (16 lines), `field.tsx`, `calendar.tsx` and `command.tsx` also drift. Identity has 9 copies (one with a real fix the library lacks, the dialog). Brand CSS: the console's `console-theme.css` equals the library's `brand/*.css` byte for byte apart from comments. Identity carries a forked 520-line copy under another attribute. Five copies of the token block exist.

**Target.** The library owns tokens, primitives, the brand contract, toast styles, `AppSplash`/`RouteProgress`/skeleton patterns, `BrandLockup` and the inline-busy Button. Apps own pages, data, and the mapping from branding JSON to `--md-*` (`consoleTheme.ts`, `identity/utils/branding.ts`, which should become one shared `applyBranding()` later).

**Migration, in order, each step shippable:**

1. **Fix in the library first** (UIX-201 tokens, UIX-203 focus/invalid, UIX-206 states/radius/shadow, the dialog fix). Tag `0.2.0`.
2. **Link it.** Add `"@maintainerd/ui": "file:../../../maintainerd-ui"` (or a workspace or registry version once published) to both apps. In each `index.css`, replace the `@theme`/`:root`/`.dark`/base/autofill blocks with `@import "tailwindcss"; @import "@maintainerd/ui/styles.css";`. Keep app-only rules (identity's `.auth-split-*` decorative art).
3. **Console: swap imports.** Run a codemod `@/components/ui/<x>` → `@maintainerd/ui`, then delete `src/components/ui/*` and `src/styles/console-theme.css`. The brand CSS is identical, so this is zero-visual-change. Keep `sidebar.tsx` local until its 16-line drift is upstreamed.
4. **Identity: rename the scope.** Switch `data-identity-theme` → `data-console-theme` (rename the attribute to the neutral `data-md-theme` in the library at the same time, and accept both for one minor version). Delete identity's forked brand block (`index.css:453-976`). Anything in it that is identity-only (the `auth-account-header` rules) becomes a small `identity.css`.
5. **Loading language** (UIX-208) and **Toaster** (UIX-209) land as library components and replace the app copies.
6. **Guardrails.** Add an ESLint `no-restricted-imports` rule for `@/components/ui/*` and a stylelint/grep CI check that fails on raw Tailwind hue classes (`(bg|text|border|ring)-(red|amber|emerald|green|blue|slate|…)-\d`) in `src/pages`. Add a library test that runs `contrast_check.py`-equivalent assertions on the token file. The `maintainerd/web` and `maintainerd-secret/web` consoles follow the same path afterwards.

Runtime branding stays where it is. The library ships the contract and defaults, never a tenant's values (as `brand/index.css` already states).

---

## 7. Tickets and order

| Order | Ticket | Why this order |
|---|---|---|
| 1 | UIX-203 Focus and invalid states erased by the brand layer (High, a11y) | A real WCAG failure on every form in both apps. Small CSS fix. |
| 2 | UIX-204 Identity `contrastColor()` picks dark text on the brand blue | A one-line bug that also affects any tenant palette. |
| 3 | UIX-207 Busy-button label typo and icons used as spinners | Visible copy bug, trivial. |
| 4 | UIX-201 Palette rebalance as a token swap (light) plus system-theme data refresh | The core of the owner's request. |
| 5 | UIX-202 Semantic colour tokens replace about 150 raw hue classes | Depends on 201's tokens. |
| 6 | UIX-205 One dark mode | Depends on 201/202. |
| 7 | UIX-206 Component state, radius, shadow and table refinements | Library-side, after the tokens. |
| 8 | UIX-210 Both auth apps consume `@maintainerd/ui` | Makes 201–206 land once instead of three times. Can start in parallel with 4. |
| 9 | UIX-208 One loading language | Needs the library consumed (210). |
| 10 | UIX-209 Themed toasts owned by the library | Same. |
| 11 | UIX-211 One source for the palette defaults (Go, seeder, TS) | Clean-up and drift guard. |
