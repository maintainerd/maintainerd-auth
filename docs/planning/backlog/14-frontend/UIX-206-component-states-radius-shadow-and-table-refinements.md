# UIX-206: Refine component states, radius, shadows and table header hierarchy without changing shapes or sizes

| Field | Value |
|---|---|
| Status | ✅ Done (compact density not added: optional, nobody asked for it) |
| Type | Design system |
| Severity | Low |
| Confidence | Confirmed (read in code; contrast computed) |
| Mode | Both |
| Component | `maintainerd-ui/src/components/ui/{button,badge,checkbox,dialog,sheet,skeleton,table,textarea}.tsx`, `styles/tokens/tailwind-theme.css`, `styles/brand/{buttons,forms,table,surfaces}.css`; `internal/shared/branding_theme_defaults.go:186,196` |
| Standard | WCAG 2.2 AA 1.4.3 (hover text), 2.3.3 / `prefers-reduced-motion`; Primer / Atlassian state models (rest, hover, active, focus, disabled) |
| Found | Frontend audit 2026-12-03 |

## Summary
The components keep their shapes and sizes. Only their states and a few stragglers are inconsistent:
- **Hover direction disagrees.** Unbranded primary hover lightens (`bg-primary/90`, white text drops to 4.32:1), while the branded hover darkens.
- **Secondary hover is invisible.** `bg-secondary/80` changes the surface by 1.011:1.
- **No pressed state exists.**
- **Radius drifts** from the 3px rule: alert 0.5rem, badge pill, checkbox 4.25px, close button 2.1px, toast 6px.
- **Six ad-hoc shadows.**
- **The table header is styled like a body row.** Same text colour, and the same background as row hover.

## Evidence
- `button.tsx:12,17` (`hover:bg-primary/90`, `hover:bg-secondary/80`); no `active:` in any variant. `brand/buttons.css` has `:hover` only.
- Radius:
  - `branding_theme_defaults.go:196` alert `"0.5rem"`;
  - `badge.tsx:8` `rounded-full` vs `brand/status-badges.css:39` `3px`;
  - `checkbox.tsx` `rounded` (unmapped in `tailwind-theme.css:14-17`);
  - `dialog.tsx`/`sheet.tsx` close `rounded-xs`;
  - react-toastify default 6px.
- Shadows:
  - `card.tsx` `shadow-xs`, `popover.tsx` `shadow-md`, `dialog.tsx` `shadow-lg`, `dropdown-menu.tsx` `shadow-md`/`shadow-lg`;
  - seeded `authFormPanelShadow`;
  - `identity/src/index.css:139` `0 24px 80px -42px rgb(15 23 42 / 0.4)`.
- Table: `branding_theme_defaults.go:186-187`. Header bg = AppBackground and text = TextPrimary; row hover = AppBackground.
- Skeleton: `skeleton.tsx` `bg-accent animate-pulse rounded-md`. Identity hand-rolls `animate-pulse` divs (`MFAPage.tsx:260-270`, `MfaShell.tsx:63-65`, `RegisterForm.tsx:138-141`). There is no reduced-motion handling.
- Textarea `px-3` vs input `px-3.5`.
- Identity's dialog has `max-h-[calc(100dvh-2rem)] overflow-y-auto` (`identity/src/components/ui/dialog.tsx:61`). The library and the console lack it, so tall dialogs overflow short screens.

## Impact
Small inconsistencies that together read as unfinished: states you cannot see, a hover that fails AA, mixed corner radii, and tables where the header does not stand out.

## Recommended fix
Apply the before/after table in `DESIGN-SYSTEM.md` §4.1–4.7 and §4.9:
1. Button: `hover:bg-primary-hover active:bg-primary-active`; secondary `hover:bg-accent active:bg-selected`; outline/ghost `active:bg-selected`; destructive uses `--destructive-hover`/`--destructive-foreground`. Brand layer: add `:active` rules reading `--md-button-*-active` (fallback to the new tokens).
2. Radius: map `--radius-xs` and `--radius` to 3px in `tailwind-theme.css`; badge, checkbox and the close button use `rounded-sm`; seeded alert radius `3px`.
3. Shadows: `--md-shadow-sm|md|lg` in tokens (values in §4.6); the primitives use them. The auth card uses `lg`.
4. Table: header text `text-muted-foreground text-[0.8125rem] font-medium`, header bottom border `--border-strong`, `[data-numeric]` tabular-nums right-aligned, `[data-state="selected"]` background `--selected`. Seeded `tableHeader.textColor` = TextMuted.
5. Skeleton: `bg-muted rounded-sm motion-safe:animate-pulse`, `aria-hidden="true"`. Replace identity's hand-rolled pulses.
6. Textarea `px-3.5`; textarea joins the input hover rule.
7. Upstream identity's dialog max-height fix.
8. Optional `data-density="compact"` on tables only.

Preserves: sizes (`h-9/10/11`), paddings, typography, the 17px root, flat 3px geometry.

## Acceptance criteria
- [ ] Every button variant has visibly distinct rest, hover, active, focus-visible and disabled states, and its text passes 4.5:1 in rest, hover and active (light and dark).
- [ ] No component renders a radius other than 3px or a full pill (avatar, switch).
- [ ] Only three shadow tokens are used in the library.
- [ ] Table headers render muted 13px medium text over a stronger divider. Numeric columns align right.
- [ ] Spinners and pulses stop under `prefers-reduced-motion: reduce`.

## Tests to add
- `button.test.tsx`: each variant carries the active and hover classes (class snapshot per variant).
- `table.test.tsx`: `data-numeric` cells get `tabular-nums`.
- Harness page: all states side by side for visual review (light and dark).

## Related
UIX-201, UIX-203, UIX-209; DESIGN-SYSTEM.md §4.

## Fix 2026-12-03
Shapes, sizes, paddings and type are unchanged.
- **Button states:** `default` uses `hover:bg-primary-hover active:bg-primary-active`. `secondary`, `outline` and `ghost` press to `active:bg-selected`. `destructive` uses `text-destructive-foreground hover:bg-destructive-hover active:brightness-95` without `dark:bg-destructive/60`. In the brand layer, every branded button darkens on press (`filter: brightness(.94)`), so a tenant colour gets a pressed state without new `--md-*` contract names.
- **Radius:** `--radius-xs` is mapped to 3px. Badge (`rounded-full` → `rounded-sm`), checkbox and the dialog/sheet close buttons are 3px; the seeded alert radius became 3px in UIX-201.
- **Elevation:** `--elevation-sm|md|lg` (§4.6 values; dark adds a `0 0 0 1px var(--border)` ring at 2× alpha). Tailwind's `shadow-2xs…2xl` map onto the three steps, so card, popover and dialog use the scale. Identity's auth card fallback is `--elevation-lg`.
- **Table:** header `text-muted-foreground text-[0.8125rem]` over `border-border-strong`, selected rows `bg-selected`, and `[data-numeric]` right-aligned with `tabular-nums` (primitive and brand layer). The seeded header text is TextMuted (UIX-201).
- **Skeleton:** `bg-muted animate-pulse rounded-sm`, `aria-hidden`. A global `prefers-reduced-motion` rule stops `animate-pulse`/`animate-spin`.
- **Textarea:** `px-3.5`. Identity's dialog `max-h-[calc(100dvh-2rem)] overflow-y-auto` fix is upstreamed to the library and the console.

Tests: library `button.test.tsx` (hover and pressed classes per variant, no `/90` fills) and `table.test.tsx` (numeric alignment, muted header).

Auth commit `feat(ui): component states, radius, elevation and table refinements (UIX-206)`. Library patch `07-UIX-206`. Not done: the harness page showing all states side by side.
