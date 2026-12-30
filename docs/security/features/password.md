# Passwords & recovery — security self-audit

_Password sign-in, lockout, reset, magic links and account enumeration._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

**Fixed in this audit:** PWD-RESET, PWD-BRUTE.

## PWD-RESET — Fixed in this audit
*Seen in ~52 CVEs of comparable products.* Examples: CVE-2026-104056, CVE-2026-33439, CVE-2026-110862, CVE-2025-71401, CVE-2025-67494.

**Attack.** Poison a reset link with a forged Host header, use a link left in an old mailbox after an email or password change, or reuse a reset or magic link.

**Our control.** Reset and magic links are signed (the host is not taken from the request), single-use by compare-and-set, and revoked on an email change, a password change and a password reset.

**Where.** `internal/authn/service_reset_password.go, internal/platform/signedurl, internal/user/service_account.go`

**Proof.** `ForgotPasswordService_SendPasswordResetEmail_TimingDoesNotRevealExistence`, `LoginWithMagicLink_AlreadySpentByConcurrentRequest`, `AccountService_VerifyEmailChange_NotifiesPreviousAddress`

## PWD-BRUTE — Fixed in this audit
*Seen in ~55 CVEs of comparable products.* Examples: CVE-2025-47275, CVE-2025-71399, CVE-2025-10470, CVE-2023-36456, CVE-2026-32600.

**Attack.** Guess passwords until one works, or many at once, or lock a victim out as a denial of service.

**Our control.** A gate takes one of the attempts left before each comparison, so a burst locks after the set number; lockout is per-account (username and email share one budget) and the limiter fails closed on a Redis outage.

**Where.** `internal/authn/service_login.go, internal/platform/security/attempt_gate.go, security.go`

**Proof.** `TestAttack_PWD_A01_ParallelPasswordGuesses`, `LoginPublic_LockoutBudgetSharedAcrossUsernameAndEmail`, `LoginPublic_RateLimited`, `ApplyLockout_ProgressiveEscalation`

## PWD-ENUM — Protected
*Seen in ~56 CVEs of comparable products.* Examples: CVE-2026-91998, CVE-2026-121844, CVE-2026-117691, CVE-2026-105210, CVE-2026-155593.

**Attack.** Tell a real account from an unknown one by the response, the timing, or a different error.

**Our control.** Unknown and known accounts answer alike, a dummy hash is compared for an unknown user so timing matches, and the send paths answer the same whether or not the address exists.

**Where.** `internal/authn/service_login.go, service_forgot_password.go, service_magic_link.go`

**Proof.** `LoginPublic_ShedHashingIsUnavailableNotAFailure`, `ForgotPasswordService_SendPasswordResetEmail_TimingDoesNotRevealExistence`, `LoginPublic_UserNotFound`

## PWD-STORE — Protected
*Seen in ~11 CVEs of comparable products.* Examples: CVE-2023-26481, CVE-2023-4918, CVE-2026-138609, CVE-2026-27932, CVE-2026-19611.

**Attack.** Recover passwords from storage, or bypass the 72-byte bcrypt limit.

**Our control.** Passwords are hashed with the tenant's policy KDF (argon2id by default), never stored reversibly; history is kept to block reuse; the hashing work is bounded so it cannot be a DoS.

**Where.** `internal/platform/security/hash.go, kdf_limit.go, password_policy.go`

**Proof.** `AccountService_ChangePassword_RejectsARecentlyUsedPassword`, `CheckPassword_UsesTheEnforcedPolicy`

