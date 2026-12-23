# AUN-027: Sign-up answers 409 for an email that has an account and 201 for one that has not

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/authn/service_register.go` (duplicate email and username answers), `POST /register` |
| Standard | No credential-flow enumeration (OWASP ASVS V2.2.3; docs/qa/README.md cases E and "account enumeration") |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
A sign-up with an email that already has an account answers 409 ("registration could not be completed with the provided details"); a new email answers 201. Anyone can test addresses against the tenant. A taken username answers 409 "username already taken", and the hosted form sends the email as the username.

## Evidence
- Case I-SGN-13: two sign-ups from different IPs, one with an existing email and one with a fresh email → 409 vs 201.
- Case I-SGN-11 shows the 409s (username in any case, email in any case).

## Impact / failure scenario
The form can be used to find out whether a person has an account, which the sign-in, reset and verification answers carefully avoid.

## Recommended fix
Answer both the same (201 and "check your email"); for an existing address send that owner a "you already have an account" mail instead. Keep the username answer out of the public form once the username is generated.

## Acceptance criteria
- [ ] A sign-up with a registered email answers like a new one and mails the owner.
- [ ] Case I-SGN-13 passes without `knownBug`.

## Tests to add
- Remove `knownBug('AUN-027', …)` from I-SGN-13 in `web/e2e/tests/identity/registration/signup.spec.ts`.
