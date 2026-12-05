# UIX-203: The brand layer's `!important` input border erases the focus border and the error border, leaving a 2.2:1 half-alpha ring as the only focus cue

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Accessibility |
| Severity | High |
| Confidence | Confirmed (traced in CSS; contrast computed) |
| Mode | Both |
| Component | `maintainerd-ui/src/styles/brand/forms.css:7-31`, `base/globals.css:11`; console `src/styles/console-theme.css:460-470`; identity `src/index.css:810-825`; every primitive using `focus-visible:ring-ring/50` (`button.tsx:8`, `input.tsx`, `select.tsx`, `textarea.tsx`, `checkbox.tsx`, `switch.tsx`, `badge.tsx`) |
| Standard | WCAG 2.2 AA 2.4.7 (focus visible), 1.4.11 (non-text contrast 3:1), 3.3.1 (error identification); 2.4.13 (focus appearance) as target |
| Found | Frontend audit 2026-12-03 |

## Summary
Branding is active on every loaded page (`data-console-theme` / `data-identity-theme` = `active`). Its input rule forces `border-color: var(--md-input-border) !important` on `input`, `select-trigger` and `textarea`, so the primitives' `focus-visible:border-ring` and `aria-invalid:border-destructive` never apply. The apps' own `border-red-500` error classes lose too.

What remains is a 3px ring at **50 % alpha**: 2.20:1 on white and 2.14:1 on the page background, below 3:1. An invalid field looks exactly like a valid one until its message is read.

## Evidence
`maintainerd-ui/src/styles/brand/forms.css:7-18`:
```css
html[data-console-theme="active"] [data-slot="input"], … {
  border-color: var(--md-input-border) !important;
```
`input.tsx` classes: `focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] … aria-invalid:border-destructive`. Without `!important`, utility classes lose to the brand rule, which is why `brand/index.css:13-17` says `!important` is everywhere.

App error styling that is also overridden: `console/src/components/inputs/FormScopeField.tsx:112` (`border-red-500 focus-visible:ring-red-500/20`), `FormPhoneFieldWithCountry.tsx`, `FormSearchableSelectField.tsx`.

Computed (`contrast_check.py`): `ring/50` on card 2.20, on background 2.14.

## Impact
Keyboard users cannot reliably see which field has focus. Users with low vision or colour-vision deficiency cannot see which fields are invalid. This fails WCAG 2.2 AA on every form in the console and on the hosted login, which is the page every customer's end users see.

## Root cause
The brand contract styles the resting state with `!important` but defines no `:focus-visible` or `[aria-invalid]` state, so the resting state wins over every state.

## Recommended fix
1. In `brand/forms.css` (and in identity until UIX-210 removes its fork), add state rules **after** the resting rule:
   ```css
   html[data-console-theme="active"] :is([data-slot="input"],[data-slot="select-trigger"],[data-slot="textarea"],[data-md-input-button]):focus-visible {
     border-color: var(--md-input-focus-border, var(--ring)) !important; }
   html[data-console-theme="active"] :is([data-slot="input"],[data-slot="select-trigger"],[data-slot="textarea"])[aria-invalid="true"] {
     border-color: var(--destructive) !important; }
   ```
2. Ring at full alpha on every primitive: `focus-visible:ring-ring/50 focus-visible:ring-[3px]` → `focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background` (5.17:1 light, 7.00:1 dark). `base/globals.css:11` `outline-ring/50` → `outline-ring`.
3. Drop the app-level `border-red-500` classes. Set `aria-invalid` on the control instead (the `FormField` in `@maintainerd/ui/form` already can), and show the message with an icon in `text-destructive-text` (UIX-202).

## Acceptance criteria
- [ ] With branding active, tabbing to an input, select, textarea, button, checkbox or switch shows a ring with ≥ 3:1 against the adjacent colour (light and dark).
- [ ] A field with `aria-invalid="true"` shows the destructive border with branding active, in both apps.
- [ ] No component uses `ring-ring/50` or `ring-*/20` for focus.

## Tests to add
- `maintainerd-ui` harness/vitest: render `Input` under `html[data-console-theme="active"]` with `aria-invalid` and assert the computed `border-color` equals `--destructive` (jsdom with the stylesheet loaded, or a Playwright visual check in the harness).
- An axe check in the console and identity e2e suites over login and one form, with branding loaded.

## Related
UIX-201 (ring colour), UIX-202 (error text colour), UIX-206 (state set), UIX-210 (identity fork removal).

## Fix 2026-12-03
The brand layer now has state rules after its `!important` resting rule: `:focus-visible` paints the border with `--ring`, and `[aria-invalid="true"]` paints it with `--destructive` (invalid comes last, so it wins while focused). They cover input, select trigger, textarea, `[data-md-input-button]`, `[data-md-date-picker-trigger]` and `[data-md-phone-country-trigger]`, in `maintainerd-ui/src/styles/brand/forms.css`, the console's `console-theme.css` and identity's forked block in `index.css`.

Every primitive's focus ring is now `focus-visible:ring-2 ring-ring ring-offset-2 ring-offset-background` (full alpha: 5.17:1 light, 7.00:1 dark), in place of `ring-ring/50 ring-[3px]`. The invalid ring is full `--destructive`, and the global outline is `outline-ring`. The calendar day and the console branding colour field follow the same rule. The console's `FormScopeField`, `FormSearchableSelectField` and `FormPhoneFieldWithCountry` drop `border-red-500 ring-red-500/20` and rely on `aria-invalid`; the phone country trigger now sets `aria-invalid` too.

Tests: the `maintainerd-ui` `tests/css-contract.test.ts` asserts the state rules exist in order and that no primitive uses `ring-ring/50`, `ring-[3px]` or `ring-destructive/20|40`.

Auth commit `fix(ui): focus and invalid states survive the brand layer (UIX-203)`. Library patch `01-UIX-203`.

Not done: the axe e2e check over login and one form (no axe harness in either e2e suite yet).
