# UIX-313: Change username shows "Validation failed" instead of the reason: the server's new_username key is not mapped to the field

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-30) |
| Mode | Both |
| Component | `web/identity/src/pages/account/security/ChangeUsernamePage.tsx` (`fields = { username: 'username', … }`; the API names the field `new_username`) |
| Standard | A server validation detail is shown on its field in words the person can act on (docs/qa/README.md cases C and G) |
| Found | QA run 2026-12-23, identity Account and profile lane |

## Summary
For `has space`, `józef` or `a@b.c` the API answers 400 `{error: "Validation failed", details: {new_username: "username may only contain letters, digits, and . _ -"}}`. The page maps `username`, not `new_username`, so the detail is dropped and a form-level alert says only "Validation failed"; the field has no error. The "already taken" rule is matched by text and works.

## Evidence
- I-ACC-30: `has space` → alert "Validation failed", no field error, no `aria-invalid`.

## Impact / failure scenario
Nothing tells the person which characters are allowed.

## Recommended fix
Map `new_username` (and `current_password`) in the `applyServerErrors` field table, and show the allowed characters in the field's hint.

## Acceptance criteria
- [ ] The charset message shows under New username; the value is kept.
- [ ] Case I-ACC-30 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-313', …)` line from I-ACC-30 in `security.spec.ts`; vitest in `ChangeUsernamePage.test.tsx`.
