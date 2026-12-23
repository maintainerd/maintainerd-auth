# UIX-251: Remove then Save on a profile with an uploaded avatar sends nothing and says nothing

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-17) |
| Mode | Both |
| Component | `web/identity/src/pages/account/profiles/ProfileFormPage.tsx` (`validateNotCleared` on `profile_url`, `removePicture` state), `AvatarField.tsx` (Remove button) |
| Standard | A destructive or saving action either does what it says or tells the person why not (docs/qa/README.md case G) |
| Found | QA run 2026-12-23, identity Account and profile lane |

## Summary
After uploading an avatar, opening the profile's edit page, choosing "Remove" and pressing "Save changes", no request is sent, no toast appears, no field shows an error and the avatar stays. The page is back at the same form. (Editing another field of the same profile saves normally.)

## Evidence
- I-ACC-17: upload `a.png`, Save → profile_url `/api/v1/profiles/{id}/picture`. Reopen, Remove, Save → no PUT, no DELETE on `/picture`, no message; `GET /profiles` still returns the same `profile_url`.

## Impact / failure scenario
An uploaded avatar cannot be removed from the UI, and the person is not told why.

## Recommended fix
Send the removal (the code path `deletePicture` exists) and clear the stored-value rule for the avatar field when the remove button was used; show the field error when a rule does block.

## Acceptance criteria
- [ ] Remove then Save deletes the stored image and shows "Profile updated".
- [ ] Case I-ACC-17 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-251', …)` line from I-ACC-17 in `profiles.spec.ts`; vitest for ProfileFormPage (remove path).
