# UIX-201: Rebalance the palette as a token swap: one brand blue, a coherent neutral scale, and AA on every text, border and control pair

| Field | Value |
|---|---|
| Status | ✅ Done (data refresh delivered by UIX-211) |
| Type | Design system |
| Severity | Medium |
| Confidence | Confirmed (contrast computed, `contrast_check.py`) |
| Mode | Both |
| Component | `maintainerd-ui/src/styles/tokens/palette.css`, `palette-dark.css`, `tailwind-theme.css`; `maintainerd-auth/internal/shared/branding_theme_defaults.go`; `web/console/src/pages/branding/templates/themeTokens.ts` (`DEFAULT_TOKENS`); a data migration for system branding rows |
| Standard | WCAG 2.2 AA 1.4.3 (text 4.5:1), 1.4.11 (non-text 3:1); Atlassian/Primer token practice (one hue per role) |
| Found | Frontend audit 2026-12-03 |

## Summary
The owner's design stays. Its colour has drifted:
- **Two brand blues.** The CSS fallback `#155dfc` (Tailwind v4 blue-600) is not the logo's `#2563eb`.
- **25 neutral hexes from four gray families.** Hue spread is 18°.
- **Seven light surface steps** within 1.07–1.21:1 of white.
- **16 of 34 rendered light pairs fail AA.**

This ticket swaps token **values** only, keeps every passing owner value, and adds the few missing tokens (`--selected`, `--border-strong`, `--primary-hover`, `--primary-active`). The full values and mapping are in `DESIGN-SYSTEM.md` §3.

## Evidence
- Primary: `palette.css:18` `oklch(0.546 0.245 262.881)` renders `#155dfc`. The branding default is `#2563eb` (`branding_theme_defaults.go:25`, `themeTokens.ts:369`), and the logo is `#2563EB`/`#1E40AF` (`maintainerd-logo-light.svg`).
- Failing light pairs (`contrast_check.py`):
  - `--muted-foreground #647084` on `--muted` 4.47 and on `--accent` 4.26;
  - input border `#d1d8e2` on card 1.44;
  - switch track 1.44 and thumb 1.34;
  - unbranded primary hover `bg-primary/90` 4.32;
  - status dots `#00bc7d` 2.31 and `#f0b100` 1.78.
- Neutral families in `themeTokens.ts:369-664` and the Go defaults: `#667085` (Untitled UI), `#647084`/`#5b677a`/`#7b8797` (custom), `#475569`/`#0f172a`/`#f8fafc` (slate), `#111827`/`#1f2937`/`#f9fafb` (gray), `#2d3748` (Chakra).
- The seeded **"light"** preset uses yet another set: `#0f172a` text, `#64748b` muted, `#e2e8f0` border, `#cbd5e1` input (`branding_theme_defaults.go:80-134`).
- `SeedBranding` skips system themes that already exist (`setup/seeder/015_branding.go:460-471`), so changing the Go defaults alone reaches new tenants only.
- System themes are not immutable. `UpdateByUUID` lets an admin edit a system theme's metadata, keeping only its name (`internal/branding/service_branding.go:478-491`). `RestoreSystem` (`:266`) resets one to the current code default.

## Impact
The UI reads slightly "off" and consumer-grade: near-identical grays from different systems, a neon blue that flashes before the brand blue, and states (hover, selected, secondary) that cannot be told apart. Muted text on hovered rows, the input boundaries and the switch tracks fail WCAG AA, which matters for enterprise procurement (VPAT/ACR).

## Root cause
The palette was assembled from Tailwind v3 defaults (branding), Tailwind v4 defaults (CSS fallback) and hand-picked grays, with no scale and no contrast check.

## Recommended fix
1. Set the light values in `@maintainerd/ui` `palette.css` per `DESIGN-SYSTEM.md` §3.6. Only these change:
   - `--primary` → `#2563eb`;
   - `--muted-foreground` → `#5a6576`;
   - `--input` → `#838b98`;
   - `--secondary` → `#f0f2f5`;
   - `--accent-foreground`/`--sidebar-accent` aligned to the scale;
   - `--destructive` → `#c72e2b`;
   - charts on the brand scale.
2. Add `--selected`, `--border-strong`, `--primary-hover`, `--primary-active`, `--destructive-hover`, `--destructive-foreground` and their `--color-*` bridges in `tailwind-theme.css`. Use them in `button.tsx` (`hover:bg-primary-hover active:bg-primary-active`; secondary `hover:bg-accent`).
3. Update the three runtime palettes in `branding_theme_defaults.go` and `DEFAULT_TOKENS` per the §3.6 runtime table:
   - default and "light" collapse onto one neutral set;
   - badge dots move to the semantic solids;
   - alert radius becomes `3px`;
   - table header text becomes TextMuted.
4. **Data migration:** for rows with `is_system = true` and name in (`default`, `light`, `dark`), overwrite `metadata` with the new default **only where it still equals the previous seeded default** (compare canonical JSON). A system theme an admin has edited is left alone. The console shows a "A newer default is available — Restore" hint, which reuses `RestoreSystem`. Never touch tenant-created themes. Log both counts.
5. **Owner decision:** the input border goes to `#838b98` (3.43:1). If the owner prefers the lighter look, use the AA fallback in §3.5 (a light border with an n400 bottom edge).

Preserves: layout, typography, spacing, 3px geometry, the navy top panel, auth visual panel colours, tenant-created themes.

## Acceptance criteria
- [ ] `python3 -I contrast_check.py` exits 0, and the token files hold exactly its "Proposed, light" values.
- [ ] No `oklch(… 0.245 …)` and no `#155dfc`-producing value remain in any palette.
- [ ] A fresh tenant and an existing tenant (after migration) both render `#2563eb` primary, `#5a6576` muted text and `#838b98` input borders.
- [ ] Tenant-created branding rows, and system themes an admin has edited, are byte-identical before and after the migration.
- [ ] Screenshots of login, the users list, a detail page and a form, before and after, attached to the PR. The layout diff is colour only.

## Tests to add
- `maintainerd-ui`: a token test that parses `palette.css` and asserts the AA pairs (port of `contrast_check.py`'s pairs).
- Go: `TestSystemBrandingDefaults_MeetAA` over the three `themePalette` sets (text/bg, muted/bg, input/card ≥ 3).
- Go integration: the migration refreshes unedited system themes and leaves an edited system theme and a custom theme untouched.
- Console: `themeTokens.test.ts` asserts `DEFAULT_TOKENS` equals the Go default (until UIX-211 makes one source).

## Related
DESIGN-SYSTEM.md §1–3; UIX-202 (semantic tokens), UIX-205 (dark), UIX-206 (component states), UIX-211 (single source).

## Fix 2026-12-03
Light tokens are swapped per DESIGN-SYSTEM.md §3.6 in `maintainerd-ui` `palette.css` and the console and identity `index.css` copies:
- `--primary`, `--ring` and `--sidebar-primary` → `#2563eb` (no more `oklch(… 0.245 …)` / `#155dfc`); `--primary-foreground` → `#ffffff`.
- `--muted-foreground` → `#5a6576`, `--input` → `#838b98` (the owner's chosen full border, 3.43:1), `--secondary` → `#f0f2f5`, and `--accent-foreground`/`--sidebar-accent*` aligned to the scale.
- `--destructive` → `#c72e2b`; charts on the brand ramp.
- New tokens, each with a `--color-*` bridge: `--selected`, `--border-strong`, `--primary-hover`, `--primary-active`, `--destructive-hover`, `--destructive-foreground`.

`button.tsx`: `hover:bg-primary-hover active:bg-primary-active`, and secondary `hover:bg-accent`. The badge and the console's `ErrorBoundary` drop `bg-primary/90`.

Go `branding_theme_defaults.go`: default and light now share one neutral set, as in the §3.6 runtime table: secondary, muted, side-nav text and hover, `#1f252e` text, borders, input `#838b98` and thumb `#ffffff`. The palette gained `DestructiveBg/Hover/Text` and `Dot*` fields, so the destructive button and status dots use the semantic solids. Table header text is `TextMuted`, and the alert radius is `3px`. The console's `DEFAULT_TOKENS` follows (card and input hover `#f6f7f9`).

Tests: `TestSystemBrandingDefaults_MeetAA` (Go, every rendered pair; dark is enabled in UIX-205), the library's `tests/palette-contrast.test.ts` (the 24 AA pairs parsed from `palette.css`), and the updated console expectations. `contrast_check.py`: PROPOSED FAILS 0.

Data: existing tenants' system themes are refreshed only while unedited, by the versioned rule in UIX-211 (no one-off migration).

Auth commit `feat(ui): palette rebalance as a token swap (UIX-201)`. Library patch `04-UIX-201`. Not done: before and after screenshots, and the console "newer default available" hint.

## Note 2026-12-26
- The owner reversed decision 5: the input border is `#d1d8e2` again (UIX-327).
