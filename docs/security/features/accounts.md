# Registration & accounts — security self-audit

_Sign-up, invitations, email/username handling and email change._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## ACC-REG — Protected
*Seen in ~292 CVEs of comparable products.* Examples: CVE-2026-33494, CVE-2025-54419, CVE-2026-91998, CVE-2026-76187, CVE-2026-4052.

**Attack.** Bypass sign-up controls, reuse or mismatch an invitation, register a username that equals another's email, or a homograph/case trick on an address.

**Our control.** Registration honours the tenant's policy (also via social login), invitations are single-use and email-matched, and addresses are normalised and tenant-unique.

**Where.** `internal/authn/service_register.go, internal/invite/service_invite.go`

**Proof.** `InviteService_SendInvite_RefusesAnExistingUsersAddress`, `EnforceRegistrationAbuseControls_Captcha`, `DeriveUsername_FollowsTheUsernameRule`

