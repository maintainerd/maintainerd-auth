# UIX-213: The metadata key input deletes capital letters instead of lower-casing them ("Department" becomes "epartment")

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-USR-18) |
| Mode | Both |
| Component | `web/console/src/hooks/useMetadataFields.ts:94-95` |
| Standard | Input sanitising must not lose what the user typed without saying so |
| Found | QA reference run 2026-12-06 (`docs/qa/reports/2026-12-06/`, console Users area) |

## Summary
Typing a metadata key with a capital letter silently removes that letter. The sanitiser strips every character outside `[a-z0-9-]` first and lower-cases afterwards, so capitals are already gone when `toLowerCase()` runs. Underscores are also removed without a message, although the profile dialog's own placeholder suggests `employee_id`.

## Evidence
- `useMetadataFields.ts:94-95`: `raw.replace(stripPattern, '').toLowerCase()` with `stripPattern = /[^a-z0-9-]/g`.
- Case C-USR-18 types `Department` in the user form's key field; the field shows `epartment` and the user is saved with `{"epartment": "qa"}`.
- Case C-USR-01 (first run) typed `employee_id`; the user was saved with `employeeid`.

## Impact / failure scenario
Admins store custom attributes under misspelt keys and do not notice. Applications that read `department` or `employee_id` from the user's metadata get nothing.

## Recommended fix
Lower-case first, then strip: `raw.toLowerCase().replace(stripPattern, '')`. Show the charset rule as a hint under the key field instead of deleting characters silently, or keep the character and report it through the existing `charset` validation message, which the hook already has.

## Acceptance criteria
- [ ] Typing `Department` gives `department`.
- [ ] A character outside the allowed set is reported, not silently dropped.

## Tests to add
- Console: `useMetadataFields.test.ts` cases for capitals, underscores and other symbols.
- Remove the `knownBug('UIX-213', …)` line from case C-USR-18 in `web/e2e/tests/console/users/`; the case then passes and guards the fix.

## Fix 2026-12-17
`useMetadataFields.sanitizeKey` lower-cases and caps the length only. A character outside the allowed set stays in the field and is reported by the existing charset validation instead of being dropped. Tests in `useMetadataFields.test.ts` (capitals, underscore with and without `allowUnderscore`). `knownBug` removed from C-USR-18.
