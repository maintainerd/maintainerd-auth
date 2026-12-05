# UIX-202: Success, warning, danger and info have no tokens; about 150 raw Tailwind hue classes fail AA and ignore the theme

| Field | Value |
|---|---|
| Status | ✅ Done (identity notice boxes kept on tokens; see below) |
| Type | Design system |
| Severity | Medium |
| Confidence | Confirmed (grep counts, contrast computed) |
| Mode | Both |
| Component | `maintainerd-ui/src/styles/tokens/*` (new semantic tokens); console `src/pages/**`, `components/badges/StatusBadge.tsx`, `components/inputs/*`; identity `src/pages/**` |
| Standard | WCAG 2.2 AA 1.4.3, 1.4.1 (colour not the only cue); GitHub Primer / Atlassian semantic roles (fill, subtle, text) |
| Found | Frontend audit 2026-12-03 |

## Summary
There is no semantic colour layer. Pages pick their own shade and opacity:
- Console: red ×31, emerald ×25, amber ×24, slate ×13, blue ×8, indigo ×3.
- Identity: emerald ×38, amber ×17, red ×5, green ×3.

"Success" is both `emerald-600` and `green-600`. Warning text is `amber-600` on `amber-500/10` (2.96:1). Field errors are `text-red-500` (3.82:1). None of these follow the dark theme.

## Evidence
- `text-emerald-600` on white 3.67, and on its `emerald-500/10` tint 3.33: for example `identity/src/pages/login/components/LoginForm.tsx:369`, `console/src/pages/security/mfa/MfaViewPage.tsx`.
- `text-amber-600` on `amber-500/10` 2.96: `console/src/pages/security/mfa/MfaViewPage.tsx:91`, `messaging/email/EmailDeliveryPage.tsx`, `messaging/sms/SMSDeliveryPage.tsx`.
- `text-green-600` 3.22: `identity/src/pages/account/phone/VerifyPhonePage.tsx`, `oauth/consent/OAuthConsentPage.tsx`.
- `text-red-500` errors 3.82: `console/src/components/inputs/FormScopeField.tsx:102,112`, `FormPhoneFieldWithCountry.tsx`, `FormSearchableSelectField.tsx`, `form/FormFileUploadField.tsx`.
- Light-only literals in the dark theme: `bg-amber-50 … text-amber-950` (`console/src/pages/clients/details/components/ClientCredentials.tsx:141`), `bg-amber-50`/`bg-red-50` (`identity/src/pages/account/erasure/ErasurePage.tsx`).
- Status dots `bg-emerald-500/amber-500/red-500` (`StatusBadge.tsx:9-13`) duplicate the seeded `#00bc7d/#f0b100/#fb2c36` (1.78–2.31:1).
- Top-nav chrome bypasses branding: `text-slate-300/400`, `bg-slate-700` (`components/navigation/AppTopNav.tsx`, `TenantSwitcher.tsx`).

## Impact
Status and feedback text is hard to read, every screen uses a slightly different green or amber, and a tenant using the dark theme sees pale amber boxes and low-contrast red text. Fixing a colour means editing dozens of pages.

## Root cause
The shadcn base has only `destructive`. Nothing else was added, so pages reached for Tailwind's palette.

## Recommended fix
1. Add to `@maintainerd/ui` tokens (light and dark, `DESIGN-SYSTEM.md` §3.3): `--success`, `--success-subtle`, `--success-text`, `--warning*`, `--info*`, `--destructive-subtle`, `--destructive-text`, with `--color-*` bridges. They are **not** tenant-brandable.
2. Mechanical replace per the §3.6 "hard-coded classes" table (`text-emerald-600` → `text-success-text`, `bg-amber-500/10` → `bg-warning-subtle` and so on).
3. Add a library `Notice` (or extend `Alert`) with `variant="info|success|warning|danger"`: subtle surface, 1px `border-<role>/30`, `-text` copy, and a leading icon (so colour is not the only cue). Replace the ad-hoc tinted boxes with it.
4. `StatusBadge` reads `--md-status-*-dot` (seeded from the semantic solids). Its own Tailwind map goes away.
5. Move top-nav slate classes to the `--md-top-*` tokens.
6. Add a CI grep that fails on `(bg|text|border|ring|from|to)-(red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone)-\d` under `src/pages` and `src/components` (excluding `components/ui`).

## Acceptance criteria
- [ ] The grep above returns 0 in both apps.
- [ ] All semantic text pairs pass ≥ 4.5:1 in light and dark (`contrast_check.py`).
- [ ] The dark theme shows no light-only tinted box (manual check: client credentials, erasure, MFA view, delivery pages).
- [ ] One `Notice` component is used for inline info, success, warning and danger messages.

## Tests to add
- `Notice` unit test: each variant renders its icon and role (`role="status"`, or `role="alert"` for danger).
- `StatusBadge` test: the dot colour comes from the CSS variable, not a class.
- The CI grep, as a lint script.

## Related
UIX-201, UIX-205, UIX-210; DESIGN-SYSTEM.md §2.2, §3.3.

## Fix 2026-12-03
Semantic tokens are added in light and dark (§3.3) to `maintainerd-ui` `palette.css`/`palette-dark.css` and to the two app copies, each with a `--color-*` bridge:
- `--success`, `--success-subtle`, `--success-text`;
- `--warning*` and `--info*` with the same three roles;
- `--destructive-subtle`, `--destructive-text`.
They are not tenant-brandable.

The mechanical replace follows the §3.6 table in both apps (script `.uix-ui-scripts/uix202.pl`): `text-emerald/green-*` → `text-success-text`, `bg-emerald-500/10` → `bg-success-subtle`, amber → warning, red → destructive, blue → info. Redundant `dark:` hue variants are dropped. The three `from-blue-500 to-indigo-600` avatar gradients become `bg-primary text-primary-foreground`. `AppTopNav`/`TenantSwitcher` slate classes read `--md-top-control-text`/`--md-top-dropdown-border` (with the default as fallback). The sidebar section label uses `text-muted-foreground`.

Notice: `Alert` (library and console copy) gains `info`, `success` and `warning` variants: subtle surface, `border-<role>/30` and `-text` copy. `destructive` moves to the same pattern. Info and success use `role="status"`, warning and danger `role="alert"`. The brand alert rule now leaves semantic variants on their own surface. `StatusBadge` already falls back to `bg-success|warning|destructive`, and branded dots come from `--md-status-*-dot` (seeded from the semantic solids in UIX-201).

Guard: `src/test/semanticColors.test.ts` in both apps fails on any raw hue class in `src/pages`/`src/components` (outside `components/ui`). It runs in CI through `npm run test:cov`. The grep returns 0 in both apps.

Tests: library `alert.test.tsx` (each variant's role and surface) and the guard above.

Auth commit `feat(ui): semantic colour tokens replace raw Tailwind hues (UIX-202)`. Library patch `05-UIX-202`.

Open: the ad-hoc tinted boxes now use the tokens (AA in light and dark) but are not all converted to `<Alert variant>`. Identity has no `alert.tsx` copy, and its flow pages (SMS login, register, recovery) are being changed by another fixer. The console's rotated-secret panel keeps its layout. Convert them when identity adopts the library (UIX-210).
