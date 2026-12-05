# AUN-016: SMS login signs in through a phone number nobody has proven, which lets a registrant keep access after the real owner recovers the account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Design change |
| Severity | Medium |
| Confidence | Likely — the code path is confirmed; whether it is reachable depends on the tenant activating accounts before email verification. Open question: is SMS login meant to work for an account whose phone was typed at signup but never proven? |
| Mode | Both |
| Component | `internal/authn/service_sms_login.go`, `internal/authn/service_register.go`, `internal/authn/service_reset_password.go` |
| Standard | NIST SP 800-63B §5.1.3.3 (OOB to a device proven to belong to the subscriber); OWASP ASVS v4 V2.5 (recovery must not leave other credentials in attacker hands) |
| Found | Re-audit 2026-11-28 |

## Summary
Registration stores any phone number as `is_phone_verified=false`. SMS login looks the user up by `users.phone` without checking that flag and, on success, marks the phone verified. That is deliberate (the comment calls SMS login "the canonical way a user satisfies" phone verification) and right for phone-first accounts. But combined with an email-first signup it opens a classic pre-account-takeover: the attacker signs up with the victim's email and the attacker's phone; the victim later recovers the account by email reset; the attacker still logs in by SMS.

## Evidence
- Signup takes the phone unverified — `internal/authn/service_register.go:526-544` (`IsPhoneVerified: false`, `newUser.Phone = *phone`).
- SMS login send/verify look up by phone only — `internal/authn/service_sms_login.go:120-129, 216-223`; no `IsPhoneVerified` check.
- Success sets the flag — `service_sms_login.go:240-254` (intentional, see comment).
- Password reset changes only password fields and sessions — `internal/authn/service_reset_password.go:165-219`; the phone stays.
- Email verification after the fact does not touch the phone — `internal/authn/service_email_verification.go:295-300`.

## Impact / failure scenario
1. Attacker registers in tenant T with `victim@example.com` and their own phone. If the tenant activates before verification, the account is live.
2. Victim tries to sign up, is told the details are taken, uses forgot-password, and takes the account over.
3. Attacker signs in by SMS at any time; the victim sees nothing wrong.

## Root cause
"Possessing the phone proves the phone" is true, but it says nothing about whether the phone belongs to the account owner when the account was claimed through a different identifier.

## Recommended fix
Open question first (see Confidence). Two options, both keep SMS login as the way a phone-first account verifies its number:
- Allow SMS login only when `is_phone_verified=true` OR the account has no verified email (phone-first account).
- Or, when the email is verified / the password is reset, clear an unverified phone (or require it to be re-proven).

## Acceptance criteria
- [ ] The scenario above no longer gives the registrant SMS access after the email owner resets the password.
- [ ] A phone-first account can still sign in by SMS and gets its phone verified on first success.

## Tests to add
- `internal/authn/service_sms_login_test.go`: unverified phone on an account with a verified email → no tokens.
- `internal/authn/service_reset_password_test.go`: reset clears an unverified phone (if that option is chosen).

## Related
- IDP-022 — phone change without step-up (the post-login version of this).
- AUN-007 — registration issues a session to an unverified account.
- AUN-015 — OTP lookup not bound to user.

## Fix 2026-11-28 (not applied)
Owner decision received: "SMS login only with a verified phone". Not implemented, because it would lock users out. Tenants with `require_phone_verification` send any user with an unverified phone (password login and magic link both return `phone is not verified`) to `/sms-login`, and that flow is today the only way to verify a phone before a session exists (`LoginForm.tsx`, `MagicLinkPage.tsx`, `service_sms_login.go` marks the phone verified on success). With the decision applied, those users cannot sign in at all. Needs an owner call: (a) keep the decision and add a different pre-session phone-verification path, or (b) the ticket's second option, which clears an unverified phone when the email is verified or the password is reset and keeps SMS login as the verification path.

## Fix 2026-11-28
Owner decision (Cognito model) implemented in commit cfeccc7f. `smsLoginService.VerifyOTP` (`internal/authn/service_sms_login.go`): a verified phone always signs in; an unverified phone is accepted, and then marked verified, only when the account's email is already verified. Otherwise the correct OTP is refused with the generic `invalid phone or OTP` and the transaction rolls back (OTP not consumed, phone not verified).
- Preserved: tenants with `require_phone_verification` still send users to `/sms-login`, and SMS login is still the pre-session way to verify a phone, now for email-verified accounts. A user with neither verified verifies the email first (email-verification OTP or magic link, which marks email verified). Phone-first accounts whose phone is already verified are unaffected.
- Tests: `TestVerifyOTP_UnverifiedPhoneRequiresVerifiedEmail` (3 cases; the refusal case fails without the fix, proved with `-overlay` against HEAD's file). Existing success-path fixtures now carry `IsEmailVerified: true`.
- Docs: `docs/features/authentication.md` gains an SMS-OTP login section.
- Residual risk (owner should know): the owner rule closes the ticket's scenario while the email stays unverified, and password reset does not verify email. But if the real email owner later verifies the email (verification OTP or magic link), a registrant's still-unverified phone becomes usable for SMS login, which then verifies it. Closing that needs the ticket's second option as well: clear an unverified phone when the email is first verified or the password is reset. Not done, because it was not in the owner decision.

## Fix 2026-11-28 (follow-up)
Commit 6abab7c7. Lead decision applied (Cognito rule): when an account's email becomes verified, an UNVERIFIED phone is cleared, which closes the residual risk noted in the previous fix.
- One rule, `shared.ClearUnverifiedPhoneSQL` (`CASE WHEN is_phone_verified THEN phone END`), added to the same UPDATE that sets `is_email_verified` at every place that does so: email-verification OTP (`authn/service_email_verification.go`), magic-link login (`authn/service_magic_link.go`, which also clears the in-memory phone so the issued ID token does not repeat it), admin "verify email" (`user/service_user.go`) and `userRepository.SetEmailVerified(true)`. A verified phone is kept.
- Not applied to `UpdateEmail` (OTP-confirmed email change by the signed-in owner): that is not the pre-account-takeover path, and clearing would drop a phone the owner just added. Invited users and setup create the account already verified with their own data, so nothing to clear.
- Tests: `TestVerifyEmail/success_clears_an_unverified_phone` (authn; fails with the line removed), `TestUserRepository_SetEmailVerified` (SQL updated), and the real-DB `TestEmailVerified_ClearsUnverifiedPhone` (tests/integration/repository: unverified cleared, verified kept, both the update map and SetEmailVerified).
- No DB change. Packages: authn, user, shared, integration/repository pass.
