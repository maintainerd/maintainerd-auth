# UIX-017: Console accessibility gaps: no live regions for loading and errors, unassociated labels, toast-only errors, no WCAG 2.2 AA pass

| Field | Value |
|---|---|
| Status | 🟨 Partial (manual WCAG 2.2 AA pass: contrast, target size and screen-reader run in a browser) |
| Type | Accessibility |
| Severity | Medium |
| Confidence | Likely (code reading; no axe or screen-reader run) |
| Mode | Console |
| Component | `web/console/src/components/layout/AppLoadingScreen.tsx`, `components/stepup/StepUpDialog.tsx`, `components/details/*`, `components/data-table/*`, row-action menus, `pages/**` forms |
| Standard | WCAG 2.2 AA (1.3.1, 2.4.7, 2.5.8, 3.3.1, 4.1.3) |
| Found | Frontend audit 2026-12-03 |

## Summary
Radix gives dialogs, menus and selects correct focus and keyboard behaviour. Around them:
- The splash and in-page skeletons announce nothing (`AppLoadingScreen.tsx:28-31` has no `role="status"`; identity's has).
- Errors are mostly toasts: a failed step-up verify, a failed save and many validation messages are not tied to the control (`aria-describedby`/`aria-invalid`), so screen-reader users miss them.
- The step-up "Verification method" `<Label>` has no `htmlFor` (`StepUpDialog.tsx:136`).
- Only 12 files set an `aria-label`; icon-only buttons are labelled with `sr-only` in some places (`pages/settings/components/MemberItem.tsx:31`) and not checked elsewhere.
- Disabled-without-reason controls (root tenant name, `TenantAddOrUpdateForm.tsx:273`) give no explanation.
- No axe check in tests, no contrast or target-size review in either theme.

## Impact
Admins who rely on assistive technology cannot complete step-up or know why a save failed. Enterprise buyers ask for a VPAT; there is no basis for one.

## Recommended fix
1. Splash and skeleton containers: `role="status" aria-live="polite" aria-busy`.
2. Form fields: the shared input components set `aria-invalid` and `aria-describedby` to the error text; server errors go to fields (UIX-016) and to an `role="alert"` summary at the top of the form.
3. Step-up dialog: associate the method label (or use a `fieldset`/`legend`), show verify errors inline.
4. Lint: `eslint-plugin-jsx-a11y`; tests: `vitest-axe` on page smoke tests.
5. Disabled controls with a reason get `aria-describedby` to a hint.
6. Contrast and focus-ring checks in both themes come from the design-system work (UIX-201, UIX-203).

Preserves: Radix primitives and current layouts.

## Acceptance criteria
- [ ] axe reports no serious or critical violations on the dashboard, a list, a detail page, a form and the step-up dialog.
- [ ] Every form error is announced and linked to its field.

## Tests to add
- `vitest-axe` smoke tests for the five screens above.

## Related
UIX-112 (identity a11y), UIX-203, UIX-201, UIX-016.

## Fix 2026-12-04
- Step-up dialog: "Verification method" is a `role="radiogroup"` labelled by its heading, options are `role="radio"` with `aria-checked`; a failed verify shows inline as `role="alert"` linked to the code input (`aria-describedby`, `aria-invalid`) instead of a toast. `lib/queryClient.ts`: a mutation with `meta.inlineError` is not also toasted (building block for UIX-012).
- Already covered on main by the design-system pass: the splash's `role="status" aria-live` (`components/ui/app-splash.tsx`) and `aria-invalid`/`aria-describedby` on every shared form field (`FieldShell`/`fieldControl`).
- Test: `components/stepup/StepUpDialog.test.tsx` (radiogroup, inline alert wired to the field).
- Left open: `role="alert"` error summaries on forms (with UIX-016), `vitest-axe` page smoke tests and `jsx-a11y` lint for the console (no npm installs in this run), `aria-describedby` hints on disabled-with-reason controls, and the WCAG 2.2 AA pass.

## Fix 2026-12-04
- Lint: `eslint-plugin-jsx-a11y` recommended config in `web/console/eslint.config.js`. Fixed what it flagged: the branding logo upload (`components/inputs/FormFileUploadField.tsx`) is now a native labelled file input (a second `<label>` replaces the click-proxy `div`, focus ring shows via `peer-focus-visible`, description and error linked by `aria-describedby`, `aria-invalid`); member-picker rows (`AddMemberDialog`, `TransferOwnershipDialog`) and the branding card's action wrapper are `role="presentation"` around their real controls; the three intentional `autoFocus` sites (delete-confirm input, feature search, date picker) carry a reasoned disable. Two pre-existing `react-refresh/only-export-components` lint errors fixed by un-exporting internal helpers (`isChunkLoadError`, `countFieldErrors`).
- axe gate: `src/test/a11y.test.tsx` + `src/test/axe.ts` (same helper as identity) on dashboard, role list, tenant detail, role form and step-up dialog; `npm run test:a11y`; the CI axe step now runs for both apps. It caught two real issues, fixed: the rows-per-page select had no name (`DataTablePagination`), and clickable table rows were `role="button"` wrapping their own menu trigger (`DataTable`, nested-interactive) — rows stay table rows, still focusable with Enter/Space.
- Dev dependencies added: `axe-core ^4.10.2`, `eslint-plugin-jsx-a11y ^6.10.2` (same as identity).
- Already done earlier: splash live region, field aria wiring, step-up radiogroup + inline error, `FormErrorSummary`, disabled root-tenant name explains why. Left: the manual WCAG 2.2 AA review (contrast/target size come from UIX-201/203).

**Tests:** `src/test/a11y.test.tsx` (5 screens + a must-fail control), `components/inputs/FormFileUploadField.test.tsx`; ran with `npx vitest run --pool=forks --poolOptions.forks.singleFork` on the touched files; `npm run lint` and `tsc -b --noEmit` clean.

**DB:** none
