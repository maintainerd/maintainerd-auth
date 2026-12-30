# AUN-042: Reset and sign-in links left in an old mailbox survive an email or password change

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (code read + test, 2026-12-31) |
| Mode | Both |
| Component | internal/user (service_account.go, service_user.go, service_user_credential.go, repository_user_token.go), internal/authn (service_reset_password.go) |
| Standard | OWASP ASVS V6 (credential recovery), CWE-640 |

## Problem

A password-reset link or a magic sign-in link already delivered to a mailbox
stayed valid after the account's email address changed or its password changed
or was reset. Anyone still holding the old link (or reading the old mailbox)
could get back in, which is exactly what changing the credential is meant to
stop.

## Change

`RevokeEmailedByUserID` revokes every outstanding reset, magic-link and
email-verification token, and it is called on an email change, a password change
and a password reset.

## Proof

`AccountService_VerifyEmailChange_NotifiesPreviousAddress` and the password-change
/ reset service tests (emailed links revoked in the same transaction).
