# UIX-314: The preferences language is never saved: the form sends `language`, the API only knows `preferred_language`

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-81) |
| Mode | Both |
| Component | `web/identity/src/services/api/account/index.ts:244-253` (`UserSettings`, `updateUserSettings`), `web/identity/src/pages/account/settings/AccountSettingsPage.tsx:20-24,60`, `internal/user/types.go:337-341` (`UserSettingRequestDTO`) |
| Standard | A saved preference is shown back as saved (docs/qa/README.md case A); UIX-117 resolves the UI locale from the saved language |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
The Preferences form posts `{ language, timezone }` and reads `settings.language` back. The API's DTO is `{ timezone, preferred_language, locale }`: Go drops the unknown `language` key, answers 200 "User setting saved successfully" and stores nothing. The toast "Preferences saved" is shown for a language that was thrown away, and a reload shows the language empty again. The UIX-117 locale resolver ("the user's `language` setting") therefore never finds a value either.

## Evidence
- Case I-ACC-81: choose "English", Save → toast "Preferences saved", `GET /user-settings` has no `preferred_language`; after a reload the select is empty.
- `POST /user-settings {"language":"en","timezone":"Asia/Manila"}` → 200; `DELETE /user-settings` returns only `timezone`.
- `POST /user-settings {"preferred_language":"en-US"}` stores it, and also sets `locale` to the same value.
- The response and `GET` carry `preferred_language`, never `language` (`UserSettingResponseDTO`).

## Impact / failure scenario
A person picks a language, is told it was saved, and the app never uses it. The same mismatch hides any server-side use of the saved language (emails, hosted-login locale).

## Recommended fix
Send `preferred_language` (and `locale`, or drop `locale` from the API) from the identity client and map `preferred_language` back to the form's `language`; add a contract test that the request keys are the DTO's JSON names.

## Acceptance criteria
- [ ] Saving a language stores it and the form shows it after a reload.
- [ ] Case I-ACC-81 passes without `knownBug`.

## Tests to add
- Identity: `services/api/account` test that `updateUserSettings` sends `preferred_language`. Remove the `knownBug('UIX-314', …)` line from I-ACC-81 in `web/e2e/tests/identity/account/settings.spec.ts`.
