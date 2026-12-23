# AUN-023: Hosted sign-up and invitation acceptance send the email as the username, which the server and the database refuse: nobody can register in the browser

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/services/api/auth/index.ts:125,188`, `web/identity/src/hooks/useAuth.ts:211`, `internal/authn/validation_register.go` (`valid.UsernameCharset`), migration check `chk_users_username_no_at` |
| Standard | Self-service registration works end to end (docs/qa/README.md case A) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The sign-up form posts `username: <email>`. The server forbids "@" in a username, so `POST /register` answers 400 "Validation failed" (the field is `username`, which the form does not show) and the person sees only "Validation failed". The invitation form does the same to `POST /register/invite`, which reaches the database check and answers 500 "Registration failed". The account is never created.

## Evidence
- Case I-SGN-01: a tenant with self sign-up open (a new tenant has it open), `/register`, a valid email and policy-compliant password, terms ticked → "Validation failed" alert, no account.
- API: `POST /register` with `username: "x@e2e.test"` → 400 `{"details":{"username":"username may only contain letters, digits, and . _ -"}}`; the same call with a username without "@" → 201 (case I-SGN-02).
- Case I-SGN-50: invitation link → set password → `POST /register/invite` 500; server log: `violates check constraint "chk_users_username_no_at"`.

## Impact / failure scenario
Self sign-up and invitation acceptance, the two ways a person gets an account without an admin, cannot complete in the shipped UI. The console setup has the same shape (inventory lead 1).

## Recommended fix
Decide the contract once: either the SPA derives a valid username (the local part plus a suffix, as the JIT path does) or the API makes `username` optional and generates it from the email. Map a `username` validation error onto the Email field in the meantime.

## Acceptance criteria
- [ ] Cases I-SGN-01 and I-SGN-50 pass without `knownBug`.
- [ ] The sign-up and invitation forms create the account; a 400 on `username` never reaches the person as a bare "Validation failed".

## Tests to add
- Remove `knownBug('AUN-023', …)` from I-SGN-01, I-SGN-16 and I-SGN-50 in `web/e2e/tests/identity/registration/`.

## Fix 2026-12-23
- Decided once, on the server: the username is derived from the email (`valid.UsernameFromEmail`, a random suffix when taken) unless one is given. `username` is optional on `POST /register`, `POST /register/invite` (new `RegisterInviteRequestDTO`) and the setup admin step (UIX-259 shape); a given username still obeys `UsernameCharset`, and an invalid one is a 400, never a 500. The identity sign-up and invitation forms and the console setup wizard no longer send the email as the username.
- Tests: `TestRegisterService_RegisterPublic` (derived, suffixed, none-given), `TestRegisterService_RegisterInvitePublic` (derived, `@` is a validation error), DTO and handler tests, `TestUsernameFromEmail`, setup `CreateAdmin` derived-username test, identity `register`/`registerInvite` service tests. I-SGN-01, I-SGN-16 and I-SGN-50 no longer carry `knownBug`.
