# Sessions — security self-audit

_Session lifetime, logout, CSRF and clickjacking._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## SES-FIX — Protected
*Seen in ~143 CVEs of comparable products.* Examples: CVE-2026-77998, CVE-2026-77995, CVE-2026-123551, CVE-2026-76187, CVE-2026-63377.

**Attack.** Keep a session alive after logout, delete, disable or password change; fix a session id; or a remember-me that never ends.

**Our control.** Logout ends only the caller's session and denylists its token; disabling or deleting a user invalidates the live cache at once; a password change revokes every refresh token and other sessions.

**Where.** `internal/authn/service_logout.go, service_refresh.go, internal/user/service_user.go`

**Proof.** `LoginService_Logout_RevocationIsDurable`, `TestSessionRevocation_AdminSuspendsUser`, `AccountService_ChangePassword_PreservesTheCallersOwnSession`

## SES-CSRF — Protected
*Seen in ~70 CVEs of comparable products.* Examples: CVE-2025-54419, CVE-2026-53913, CVE-2025-54369, CVE-2021-41275, CVE-2021-41274.

**Attack.** Act as the signed-in user from another site (CSRF), or frame a page to steal clicks (clickjacking).

**Our control.** Cookie-authenticated mutations require a CSRF token; the security middleware sets framing and transport headers.

**Where.** `internal/platform/middleware/csrf.go, security_middleware.go`

**Proof.** `LoginPublicRoute_CookieRefreshAndLogoutRequireCSRF`, `CORSMiddleware_AllowsARegisteredOriginThroughTheRealResolver`

