# AUN-025: A locked-out sign-in is shown as a generic throttle; the lockout code and the reset and backup-code links never appear

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/platform/security/security.go:412,515` (lock answers 429 without a code), `internal/authn/service_login_lockout.go:24` (the DB path answers 401 `account_locked`), `web/identity/src/services/api/client.ts:204-222` (every 429 becomes `rate_limited`; `account_locked` is mapped from 423 only), `web/identity/src/pages/login/components/LoginForm.tsx` (`lockedHelp`) |
| Standard | Lockout behaviour is explained to the person (docs/qa/README.md case H) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
After five wrong passwords the next sign-in answers 429 "account is locked for 30m0s…" with no `code`. The client turns every 429 into `rate_limited`, so the page reads "Too many attempts. Wait 1,800 seconds and try again." and the "Reset your password or use a backup code" links (`login.form.lockedHelp`, shown only for `account_locked`) never render. The same account typed as its email answers a different shape (401 with `code: "account_locked"`).

## Evidence
- Case I-LGN-30: five wrong passwords, then the sixth try: alert "Too many attempts…" + countdown, no help links.
- Case I-LGN-34 asserts the links.
- API: username typed → 429 `{"error":"account is locked for 30m0s due to too many failed login attempts"}`; email typed → 401 with `code: account_locked`.

## Impact / failure scenario
A person locked out of their account is told to wait half an hour and is not offered the two ways around it, which the product built for exactly this moment.

## Recommended fix
Answer a lockout with one status and `code: "account_locked"` (423 or 429) from both paths, and have the client map the code, not only the status, to `account_locked`.

## Acceptance criteria
- [ ] Both identifiers answer a lockout in one shape with `code: account_locked` and a Retry-After.
- [ ] The sign-in page shows the lock message and the reset / backup-code links; case I-LGN-34 passes without `knownBug`.

## Tests to add
- Remove `knownBug('AUN-025', …)` from I-LGN-34 in `web/e2e/tests/identity/sign-in/protection.spec.ts`.

## Fix 2026-12-23
- A lockout is one answer from both stores: 429, `code: account_locked`, `Retry-After`, one text (`apperror.NewAccountLocked`; the limiter's lock is told apart by `security.ErrAccountLocked`). It is keyed on what was typed, so an unknown identifier answers alike. The identity client maps a 429 carrying that code to `account_locked`, so the reset and backup-code links show.
- Tests: `TestAccountLockedAnswer`, `TestLoginPublic_RateLimited` (code), `TestCheckRateLimit_LockedAccount`, identity `client.test.ts`. I-LGN-34 no longer carries `knownBug`.
