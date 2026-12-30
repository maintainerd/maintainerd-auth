# Multi-factor & passkeys — security self-audit

_TOTP, SMS and email one-time codes, backup codes, WebAuthn passkeys and step-up._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

**Fixed in this audit:** MFA-BRUTE.

## MFA-BYPASS — Protected
*Seen in ~97 CVEs of comparable products.* Examples: CVE-2025-34063, CVE-2021-32637, CVE-2026-91998, CVE-2024-54294, CVE-2023-4612.

**Attack.** Reach a protected action without the second factor: skip the challenge, enrol a new factor on a half-authenticated session, or step up with a factor just added.

**Our control.** A tenant that requires MFA refuses a password-only login before tokens; adding a factor once the account holds one needs a fresh step-up; the interactive endpoints accept only a hosted-login session.

**Where.** `internal/authn/service_login.go, internal/mfa/routes.go, service_mfa_stepup.go`

**Proof.** `LoginPublic_TenantMFAPolicyRequiresChallengeBeforeTokens`, `SelfMFARoutes_EnrollmentIsGatedOnceAFactorExists`, `MFAService_SensitiveActionStepUpRequired`

## MFA-BRUTE — Fixed in this audit
*Seen in ~93 CVEs of comparable products.* Examples: CVE-2025-46572, CVE-2026-46495, CVE-2026-92289, CVE-2026-28498, CVE-2026-117691.

**Attack.** Guess a TOTP/SMS/email code or a backup code, many at once, reuse a code, or reuse a TOTP step.

**Our control.** Every code comparison takes a place before the guess (so a burst cannot outrun the limit), a TOTP step is single-use, and codes are compared in constant time.

**Where.** `internal/mfa/service_mfa_totp.go, service_mfa.go, internal/platform/security/attempt_gate.go`

**Proof.** `TestAttack_MFA_A01_ParallelCodeGuesses`, `MFAService_VerifyTOTP_StepWindowOnTheInjectedClock`, `OneTimeCodeComparisonsAreConstantTime`, `MFAService_RedeemBackupCode`

## MFA-WEBAUTHN — Protected
*Seen in ~45 CVEs of comparable products.* Examples: CVE-2026-146670, CVE-2026-115770, CVE-2026-105209, CVE-2026-110796, CVE-2026-62263.

**Attack.** Replay a WebAuthn assertion, use a passkey across tenants or origins, or an increasing sign-count that never goes up.

**Our control.** The ceremony checks origin and the RP ID, binds the challenge, and guards the stored sign-count update.

**Where.** `internal/mfa/service_webauthn.go`

**Proof.** `WebAuthnService_RegistrationAndAuthenticationCeremonies`, `UserMFAWebAuthnCredentialRepository_UpdateSignCount_Guarded`, `WebAuthnService_waForOrigin`

