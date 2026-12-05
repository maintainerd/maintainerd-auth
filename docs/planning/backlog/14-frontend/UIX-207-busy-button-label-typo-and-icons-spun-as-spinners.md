# UIX-207: Busy buttons read "Saveing Changes...", "Updateing Client..." and "Createing…", and three dialogs spin the action icon instead of a spinner

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/console/src/components/form/FormSubmitButton.tsx:20`, `web/identity/src/components/form/FormSubmitButton.tsx:20`; `console/src/pages/identity-providers/details/components/ConnectClientDialog.tsx:192`, `console/src/pages/clients/details/components/ConnectProviderDialog.tsx:187`, `console/src/pages/registration-flows/details/components/AssignRegistrationFlowRolesDialog.tsx:212` |
| Standard | Content style (sentence case, `…`); WCAG 4.1.3 (status messages, `aria-busy`) |
| Found | Frontend audit 2026-12-03 |

## Summary
`FormSubmitButton` derives its busy label by appending "ing" to the verb:
```ts
const defaultSubmittingText = `${submitText.replace(/^(Create|Update|Add|Save|Delete)/, '$1ing')}...`
```
Only "Add" → "Adding" is correct. Callers that pass no `submittingText` show misspelled labels:
- "Save Changes" → **"Saveing Changes..."**: `MfaConfigPage.tsx:402`, `TokenConfigPage.tsx:239`, `PasswordPoliciesPage.tsx:397`, `RegistrationConfigPage.tsx:234`, `ThreatDetectionPage.tsx:240`, `LockoutConfigPage.tsx:226`, `SessionManagementPage.tsx:246`, `EmailConfigPage.tsx:270`, `SMSConfigPage.tsx:315`;
- "Update Template" → **"Updateing Template..."**: `EmailTemplateForm.tsx:290`, `SmsTemplateForm.tsx:262`.

Identity has the same helper; its callers all pass text today.

Separately, three console dialogs spin the action's own icon (`Link2`, `Plus`) as a spinner. Busy copy also mixes `...` (console, 16 places) with `…` (identity).

## Impact
Misspelled UI copy in core security settings pages makes the product look unfinished. A spinning "+" or chain-link icon reads as a glitch.

## Root cause
A string helper that assumes every verb takes "ing" unchanged. There is no shared busy-button primitive.

## Recommended fix
1. Delete the derivation. Busy state keeps the label and adds a spinner, and changes the text only when `loadingText` is passed (UIX-208 `Button loading`). Until UIX-208 lands, a lookup is enough: `{Create: 'Creating', Update: 'Updating', Save: 'Saving', Delete: 'Deleting', Add: 'Adding'}`.
2. Replace `<Link2 className="… animate-spin" />` and `<Plus className="… animate-spin" />` with `Loader2` (or the `Button loading` prop).
3. Normalise busy copy to `…` (one character).

## Acceptance criteria
- [ ] No rendered label contains "eing".
- [ ] Only `Loader2` (via `Button loading`) spins.
- [ ] `grep -rn '\.\.\.' src --include=*.tsx` shows no busy label with three dots.

## Tests to add
- `FormSubmitButton.test.tsx` (both apps): "Save Changes" → "Saving Changes…", "Update Template" → "Updating Template…", "Create tenant" → "Creating tenant…", "Send Invite" → label kept with spinner.

## Related
UIX-208; DESIGN-SYSTEM.md §5 tier 4.

## Fix 2026-12-03
`FormSubmitButton` (console and identity, now the same file) no longer derives an "-ing" label. While busy it keeps its label, shows a `Loader2` spinner (`motion-safe:animate-spin`, `aria-hidden`), sets `aria-busy="true"` and is disabled. It shows `submittingText` only when the caller passes one. This is the UIX-208 tier-4 rule, so the 9 "Save Changes" settings pages and the 2 "Update Template" forms now read "Save Changes" plus a spinner, never "Saveing…".

`ConnectClientDialog`, `ConnectProviderDialog` and `AssignRegistrationFlowRolesDialog` now spin `Loader2` instead of their `Link2`/`Plus` icons. Busy and loading copy uses the one-character `…` in both apps (83 files, tests updated with them). The library's `command.tsx` default description changed with them.

Tests: `FormSubmitButton.test.tsx` in both apps covers "Save Changes", "Update Template", "Create tenant" and "Send Invite": the label is kept, a spinner shows, `aria-busy` is set and the text never contains "eing". It also checks that the explicit `submittingText` is used and that the idle state has no spinner.

Auth commit `fix(ui): busy buttons keep their label and spin only Loader2 (UIX-207)`. Library patch `03-UIX-207`.
