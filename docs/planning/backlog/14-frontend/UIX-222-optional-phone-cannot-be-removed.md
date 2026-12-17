# UIX-222: An optional phone cannot be removed: the emptied phone field still holds the dial code and fails validation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-80) |
| Mode | Both |
| Component | `web/console/src/components/inputs/FormPhoneFieldWithCountry.tsx:118-122` (`emitChange`), `web/console/src/pages/users/form/UserAddOrUpdateForm.tsx` (`phone: data.phone \|\| undefined`); server side already correct (`internal/user/service_user.go:733-757`) |
| Standard | An optional field must be clearable |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
Phone is optional on the user form, but once it holds a number it cannot be emptied. Deleting every digit makes the field emit the country dial code alone (`"+1"`), which fails "Invalid phone number format", so the form refuses to save. The same happens on the create form: type a digit, delete it, and Create User is blocked until the page is reloaded.

## Evidence
- `FormPhoneFieldWithCountry.tsx:120`: `const formatted = digits ? … : country.dial`; with no digits the form value is `"+1"`, not empty.
- `userSchema.ts` only treats `''` as empty (`transform((value) => (value === '' ? undefined : value))`), so `"+1"` reaches `isValidPhone` and fails.
- Case C-USR-80: edit a user with a phone, clear the number, Update User: the field shows "Invalid phone number format" and the summary "1 field needs attention".
- Even with the field fixed, the form sends `phone: data.phone || undefined`, i.e. it omits the field, and the server treats an absent phone as "no change" (`internal/user/service_user.go:733`, `phoneChanged := phone != nil && …`). The server already removes the phone for an explicit `""` (`:752-753`, `updates["phone"] = ptr.PtrOrNil(phoneStr)`), so the console only has to send it.

## Impact / failure scenario
An admin cannot remove a wrong or former phone number from an account, which keeps SMS OTP going to that number. Creating a user after touching the phone field needs a reload.

## Recommended fix
Emit `''` when there are no digits, and on update send `phone: ""` when the field was cleared (keep omitting it only when the field was never touched). No server change is needed.

## Acceptance criteria
- [ ] Clearing the phone on edit saves the user without a phone.
- [ ] Typing then deleting a phone on create does not block Create User.
- [ ] Leaving the phone untouched on edit keeps it.

## Tests to add
- Console: `FormPhoneFieldWithCountry.test.tsx` (no digits → empty value); `UserAddOrUpdateForm.test.tsx` (cleared phone is sent as empty).
- Remove the `knownBug('UIX-222', …)` line from case C-USR-80 in `web/e2e/tests/console/users/edit.spec.ts`.

## Fix 2026-12-17
`FormPhoneFieldWithCountry` emits `''` when there are no digits, and the edit form sends `phone: ""` so the server clears it (no server change). Tests: `FormPhoneFieldWithCountry.test.tsx`, `UserAddOrUpdateForm.test.tsx` (cleared phone is sent as empty). `knownBug` removed from C-USR-80.
