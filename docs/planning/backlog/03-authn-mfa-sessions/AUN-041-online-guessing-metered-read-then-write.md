# AUN-041: Online guessing is metered read-then-write, so a burst outruns the limit

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (attack run on a test copy, 2026-12-31) |
| Mode | Both |
| Component | internal/platform/security, internal/authn, internal/mfa, internal/user |
| Standard | OWASP ASVS V6 (rate limiting), NIST SP 800-63B §5.2.2, CWE-307 |

## Problem

Every credential check read the attempt counter, compared the guess, then wrote
the failure. Guesses sent in the same instant all read the same count and were
all compared before the lockout fired. On a test copy, 40 password guesses at
once had 20 compared before the account locked (the limit is 5); backup codes
behaved the same. This is the class of Keycloak's CVE-2024-4629.

Affected: password sign-in and the account key; MFA TOTP, backup-code, SMS and
email-OTP verification; the `/account` password-verifying endpoints; backup-code
recovery; email-change and phone-verify codes.

## Change

A new `security.BeginAttempt(identifier, max)` gate takes one of the places left
for an identifier (max minus failures recorded, at least one) before each guess
is compared; the rest wait briefly or are refused with 429. The number compared
at once can no longer exceed the limit. Sends (`CountSend`) are gated the same
way so a burst cannot exceed the per-recipient budget.

## Proof

`TestAttack_PWD_A01_ParallelPasswordGuesses`, `TestAttack_MFA_A01_ParallelCodeGuesses`
(tests/integration/attack_race_test.go).
