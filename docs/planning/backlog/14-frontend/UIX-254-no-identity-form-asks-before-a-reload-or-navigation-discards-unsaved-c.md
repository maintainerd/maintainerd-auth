# UIX-254: No identity form asks before a reload or navigation discards unsaved changes

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-91) |
| Mode | Both |
| Component | `web/identity/src/pages/account/settings/AccountSettingsPage.tsx` (and every identity form: profile, security, MFA setup); no `beforeunload` or router blocker anywhere in `web/identity/src` |
| Standard | Taxonomy case J: Reload and Back on a dirty form prompt first (docs/qa/README.md); the console forms do it |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
The console guards its dirty forms with a `beforeunload` prompt and a "Discard changes?" dialog. The identity app has neither: `grep -rn "beforeunload\|useBlocker" web/identity/src` finds nothing. A reload (or Back) on a half-edited preferences form discards the edit silently.

## Evidence
- Case I-ACC-91: pick a timezone (form dirty, Save enabled), reload: no dialog is raised, the choice is gone, nothing was written.

## Impact / failure scenario
A person loses an edit with no warning. Low severity: the identity forms are short, but the same is true of the profile form (many fields) and the change-email/username forms.

## Recommended fix
Share the console's dirty-form guard (a hook that registers `beforeunload` while `formState.isDirty` and blocks router navigation with the "Discard changes?" dialog) and use it on the preferences, profile and security forms.

## Acceptance criteria
- [ ] Reload on a dirty identity form raises the browser prompt; a clean form does not.
- [ ] Case I-ACC-91 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-254', …)` line from I-ACC-91 in `web/e2e/tests/identity/account/settings.spec.ts`; add the same case for the profile form.
