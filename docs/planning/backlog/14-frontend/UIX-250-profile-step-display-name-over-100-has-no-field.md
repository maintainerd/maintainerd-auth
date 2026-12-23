# UIX-250: A first and last name the fields allow (100 + 100) fail on "Display name must be at most 100 characters", a field the page does not show

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/pages/register/profile/components/RegisterProfileForm.tsx` (builds `display_name` from first + last), `internal/user/validation_profile.go` (display name ≤ 100) |
| Standard | Client and server limits agree; an error names a field the person can fix (docs/qa/README.md cases D and G) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The form composes `display_name = first_name + " " + last_name` and the server caps it at 100, while each name is allowed 100. Any pair whose total passes 99 characters is refused with an error on a field that is not on the page.

## Evidence
- Case I-SGN-67: first name 100 × "a", last name 100 × "b" → 400 `{"details":{"display_name":"Display name must be at most 100 characters"}}`, shown as "Display name must be at most 100 characters" with nothing to edit.
- Case I-SGN-62 shows 40 + 40 characters saved.

## Impact / failure scenario
People with long names (or a long unicode name) cannot finish the profile step.

## Recommended fix
Truncate the composed display name to 100 (or raise the server limit to 201) and map a `display_name` error onto the last-name field.

## Acceptance criteria
- [ ] 100 + 100 characters are saved.
- [ ] Case I-SGN-67 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-250', …)` from I-SGN-67 in `web/e2e/tests/identity/registration/invite-profile.spec.ts`.
