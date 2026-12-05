# UIX-016: Two forms are thousands of lines of `useState`, and the server-field-error mapping is copied into ten forms

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Maintainability |
| Severity | Low |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx` (1390 lines, 30 `useState`), `pages/branding/templates/form/BrandingForm.tsx` (3449 lines), the `fieldErrors` blocks in `pages/security/*`, `pages/policies/form`, `pages/users/form`, `pages/tenants/form`, `pages/identity-providers/form` |
| Standard | react-hook-form + schema per form (used by 32 other forms here) |
| Found | Frontend audit 2026-12-03 |

## Summary
32 forms use react-hook-form + yup; the two biggest do not. `ClientAddOrUpdateForm` keeps 30 pieces of state by hand and runs a multi-request save (UIX-003); `BrandingForm` is 3449 lines. Separately, the block "for each server field error, map the backend key to a form field and `setError`" is pasted into at least ten forms with local `BACKEND_FIELD_MAP`s.

## Evidence
- Size: `wc -l` above; `grep -c useState ClientAddOrUpdateForm.tsx` → 30.
- Copies: `pages/security/token/TokenConfigPage.tsx:98`, `threat-detection/ThreatDetectionPage.tsx:96`, `lockout/LockoutConfigPage.tsx:90`, `registration/RegistrationConfigPage.tsx:93`, `mfa/MfaConfigPage.tsx:158`, `session-management/SessionManagementPage.tsx:99`, `password-policies/PasswordPoliciesPage.tsx:156-166`, `pages/policies/form/PolicyAddOrUpdateForm.tsx:159`, `pages/users/form/UserAddOrUpdateForm.tsx:164`, `pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx:284`, `pages/tenants/form/TenantAddOrUpdateForm.tsx:155-173`.

## Impact
Every client-config change (TOK-011, TEN-014, OAU-021 this week) touched the 1390-line file; regressions there are hard to review and test.

## Recommended fix
1. `applyServerErrors(setError, parsedError, fieldMap)` in `shared/forms`, used by every form; field maps live next to each schema.
2. Split `ClientAddOrUpdateForm` into sections (identity, URIs, grants and PKCE, tokens and sessions, logout, keys) driven by one `useForm` with a yup schema; capability rules stay in `clientTypeConfig.ts`.
3. Split `BrandingForm` by tab (colours, logos, login page, legal) with one form context.

Preserves: current fields, validation rules, capability matrix, UX.

## Acceptance criteria
- [ ] No form keeps its own copy of the field-error loop.
- [ ] `ClientAddOrUpdateForm` uses react-hook-form; no file over 600 lines in `pages/clients/form`.

## Tests to add
- `applyServerErrors.test.ts`; existing client form tests extended per section.

## Related
UIX-003, UIX-004, UIX-010.

## Fix 2026-12-04
- Not started: the shared `applyServerErrors` helper must replace the field-error block in ~20 forms with differing keyword hints, and the two god-form splits are a dedicated refactor. Deferred to keep this pass's diff reviewable.

## Fix 2026-12-04
- Shared server-error mapping: already done on main — every form uses `applyServerErrors` (`components/form/serverErrors.ts`); no form keeps its own field-error loop.
- `ClientAddOrUpdateForm` (1358 lines): split into `useClientFormState.ts` (the non-RHF state, its hydration, URI handlers, `buildConfig` for the saved config blob), `ClientOAuthSections.tsx` (OAuth flow, tokens, keys, service identity, logout, step-up cards), `ClientUriSections.tsx` (URIs, web origins, metadata), `ClientCredentialsPanel.tsx` (one-time secret view); create/update payloads share one body. Every file in `pages/clients/form` is under 600 lines (main form 560).
- `BrandingForm.tsx` (3432 lines → 784): theme editor, token groups, preview style helpers and the login/component/input/control previews moved to their own modules (pure move).
- Left: moving the client form's ~30 `useState` fields into react-hook-form + a yup schema (a behaviour-bearing rewrite with its own review), and splitting BrandingForm's main component per tab with a form context.

**Tests:** pure refactor; existing suites unchanged and green: `npx vitest run --pool=forks --poolOptions.forks.singleFork src/pages/clients` (113 passed), `src/pages/branding` (20 passed); `tsc -b --noEmit` and lint clean.

**DB:** none

## Fix 2026-12-06
- **Client form on react-hook-form.** `pages/clients/form/useClientFormState.ts` (31 `useState`) is replaced by `useClientForm.ts`: one `useForm` with `clientSchema` (`yupResolver`). One `reset()` hydrates from the fetched client and its config (`keepDirtyValues`, so an edit made before the config arrives is kept). The client-type change applies the type's OAuth defaults, and `buildConfig`/metadata come from the form values. `ClientOAuthSections.tsx` and `ClientUriSections.tsx` read the form through `useFormContext`; the URI lists are field arrays. `ClientAddOrUpdateForm.tsx` is 485 lines; every file in `pages/clients/form` is under 600. Save payloads are unchanged: the new exact-body create and update tests also pass against the previous code.
- **One schema per rule.** `lib/validations/clientSchema.ts` absorbs the imperative `validateClientOAuthConfig`/`validateClientKeys` checks (both deleted). The rules: name, display name and domain lengths; at least one grant type; `client_credentials` refused on public clients and with auth method `none`; `authorization_code` refused on M2M; a response type where the type uses them; an auth method, `none` refused on confidential clients, secret methods refused on public ones; `client_credentials` needs scopes; no wildcard scopes; access and refresh lifetimes above 0, refresh at least access; session timeouts blank or a number, absolute at least idle; back-channel session needs a URI; redirect URIs per client type; one key source; `private_key_jwt` needs keys; JWKS shape; JWKS URL. Capability rules stay in `clientTypeConfig.ts`. Three messages moved from `clients.form.errors.*` to `validation.client.*`.
- **BrandingForm split per section with one form context.** `BrandingForm.tsx` 789 → 349 lines; `BrandingLogoFields.tsx`, `BrandingLinkFields.tsx`, `BrandingThemeSections.tsx` and `LoginPageSettings.tsx` share it through `FormProvider`. `brandingSchema.ts` now holds the editor state too (tokens, logo mode and data, login page copy, presentation) with defaults; the existing rules are unchanged.
- **Behaviour changes (deliberate).** (1) A client settings-rule error still shows the same toast in the same order, and now also appears under its field (auth method, scopes, lifetimes, timeouts, keys, back-channel switch) and counts in the "fields need attention" summary, like every other RHF form. (2) The branding unsaved-changes guard now covers theme-token edits, the logo URL/upload switch and a logo upload; before, these could be lost without a prompt (a limitation noted in the old code). (3) Undoing a change on the client form leaves it clean; before, any touch kept it dirty. The metadata editor keeps its old behaviour.
- Known limit: `clientSchema.ts` imports `clientTypeConfig` from `pages/clients/form` and `brandingSchema.ts` imports `themeTokens` from `pages/branding/templates`, as `lib/branding/consoleTheme.ts` already does.

**Tests:** `clientSchema.test.ts` and `brandingSchema.test.ts`: one valid and one invalid case per rule. `ClientAddOrUpdateForm.test.tsx`: "reports a settings rule as a toast and blocks the save", "shows a session timeout rule on its field and saves once it is fixed", "applies the new client type's OAuth defaults when the type changes", plus whole-body create and update assertions. New `BrandingForm.test.tsx`: a link rule blocks the save, the create payload, logo upload, edit hydration with saved tokens and page copy, and both cancel-guard cases.

**DB:** none
