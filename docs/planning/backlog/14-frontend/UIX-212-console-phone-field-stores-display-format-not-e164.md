# UIX-212: The console stores a user's phone in display format ("+1 (202) 555-0143"), not E.164

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-17) |
| Mode | Both |
| Component | `web/console/src/components/inputs/FormPhoneFieldWithCountry.tsx:118-122` (`emitChange`), `internal/user/validation_user.go:35-44` (accepts any `IsValidPhoneNumber` string as is) |
| Standard | E.164 (ITU-T); OIDC Core 5.1 `phone_number` (E.164 RECOMMENDED) |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
Creating or editing a user with a phone in the console saves the string the field displays, e.g. `+1 (202) 555-0143`. The API, the seeding scripts and the identity app send `+12025550143`. The same number is therefore stored in two shapes depending on where it was entered.

## Evidence
- `FormPhoneFieldWithCountry.tsx:120`: `const formatted = digits ? `${country.dial} ${formatPhone(digits)}` : country.dial`, and that value goes to the form (`onChange(formatted)`), not only to the input.
- Case C-USR-17 creates a user with phone `2025550144` (+1) and reads it back: `"phone": "+1 (202) 555-0144"`.
- The server validates the format but does not normalise it (`validation_user.go:35-44`).

## Impact / failure scenario
SMS OTP and SMS MFA hand the stored string to the provider; most providers want E.164. Uniqueness checks, search by phone and the `phone_number` claim see two different strings for one number, so a duplicate can slip through and a relying party receives a non-standard claim.

## Recommended fix
Emit E.164 from the field (`${country.dial}${digits}`) and keep the pretty format for display only. Normalise on the server too (parse and re-format to E.164 in the user service before saving), so every entry path stores one shape. Migrate existing rows by stripping everything but `+` and digits.

## Acceptance criteria
- [ ] A phone entered in the console is stored as `+<digits>`.
- [ ] A phone sent to the API with spaces or brackets is stored as E.164.
- [ ] The edit form still shows the formatted number.

## Tests to add
- Console: `FormPhoneFieldWithCountry.test.tsx` asserts `onChange('+12025550143')`.
- Go: `TestUserService_Create_NormalisesPhoneToE164`.
- Remove the `knownBug('UIX-212', …)` line from case C-USR-17 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-17
`FormPhoneFieldWithCountry` emits `+<digits>` (E.164) and shows the pretty format in the input only. The user service normalises the phone with the new `valid.NormalizePhone` on create and update, so API and console entries store one shape. Tests: `FormPhoneFieldWithCountry.test.tsx`, `TestNormalizePhone`, create/update assertions in `service_user_test.go`, `UserAddOrUpdateForm.test.tsx`. `knownBug` removed from C-USR-17. Not done: the migration of existing rows (strip all but `+` and digits); the product is pre-v0.2.0 and migrations are create-only.
