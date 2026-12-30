# Platform — security self-audit

_Denial of service, secrets in logs, TLS and safe defaults._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## DOS — Protected
*Seen in ~141 CVEs of comparable products.* Examples: CVE-2026-77279, CVE-2025-71401, CVE-2025-65015, CVE-2026-82441, CVE-2026-56766.

**Attack.** Exhaust the server with slow requests, many login attempts, or high metric-label cardinality.

**Our control.** Per-IP and per-tenant rate limits, a bounded hashing pool, slow-loris timeouts on outbound fetches, and body-size limits.

**Where.** `internal/platform/middleware/rate_limit.go, internal/platform/security/kdf_limit.go`

**Proof.** `LoginPublic_RateLimited`, `ClientKeySets_SlowLorisTimesOut`, `OAuthPublicRoute_TokenRateLimitWrapsEndpoint`

## INFO-LOG — Protected
*Seen in ~188 CVEs of comparable products.* Examples: CVE-2026-82434, CVE-2026-123551, CVE-2025-34063, CVE-2026-33757, CVE-2026-135672.

**Attack.** Find a password, token, secret or code in a log, an error, an audit row or an export.

**Our control.** Secrets and bearer values are never logged (reset tokens are logged only as a short hash), the audit log carries no password material, and account export excludes secrets.

**Where.** `internal/authn/service_reset_password.go (resetTokenLogRef), internal/platform/logging/pii_handler.go`

**Proof.** `Invite_IsNeverSerialisedIntoAuditPayload`, `AccountService_ExportAccountData_AllCategoriesNoSecrets`, `IdpResult_NeverExposesSecret`, `EmailLinks_MissingTemplateIsAnError`

## PLT-TLS — Protected
*Seen in ~54 CVEs of comparable products.* Examples: CVE-2024-32962, CVE-2025-9312, CVE-2026-90942, CVE-2019-14910, CVE-2026-9090.

**Attack.** Downgrade or intercept a server-to-server connection (STARTTLS, certificate verification).

**Our control.** Outbound TLS verification is never disabled; the mail path keeps its TLS settings.

**Where.** `internal/platform/security/outbound.go (NewTransport), internal/platform/email/smtp.go`

**Proof.** `PinnedSafeDialContext_RefusesRestrictedAddresses`

## PLT-DEFAULT — Protected
*Seen in ~290 CVEs of comparable products.* Examples: CVE-2026-82434, CVE-2026-77998, CVE-2026-123551, CVE-2024-45409, CVE-2024-32962.

**Attack.** Reach an unauthenticated setup route, a default admin credential, a debug endpoint, or an open registration surface.

**Our control.** Setup is a one-time gated bootstrap; there is no default admin password; dynamic registration is control-plane only; the internal plane refuses to boot half-wired.

**Where.** `internal/setup/handler_setup.go, internal/oauth/routes.go, internal/server/grpc_interceptors.go`

**Proof.** `TestOAuthCIBAService_Initiate`, `OAuthInternalRouteWithRegistration_NilHandlerRefusesToMount`, `PublicDiscoveryOmitsControlPlaneOnlyEndpoints`

