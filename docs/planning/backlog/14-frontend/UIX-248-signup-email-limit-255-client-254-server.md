# UIX-248: The sign-up form accepts an email of 255 characters; the server refuses anything over 254

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/lib/validations/authSchema.ts:116-120` (`max(255)`), `internal/platform/valid` (`IsValidEmail`) |
| Standard | Client and server limits agree (docs/qa/README.md case D) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The form lets a 255-character address through; the server answers 400 `{"details":{"email":"email must be a valid email address"}}`, which says nothing about length. The same 255 limit is on the forgot-password form.

## Evidence
- Case I-SGN-07: 256 → client error "Email must not exceed 255 characters"; 255 → request sent. Case I-SGN-08 (API): 254 → 201, 255 → 400.

## Impact / failure scenario
A person with a valid-looking very long address gets a vague error after submitting.

## Recommended fix
Use 254 in the client schemas (RFC 5321) or raise the server limit; keep one constant.

## Acceptance criteria
- [ ] A 255-character email is refused on the form with the length message.
- [ ] Case I-SGN-07 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-248', …)` from I-SGN-07 in `web/e2e/tests/identity/registration/signup.spec.ts`.
