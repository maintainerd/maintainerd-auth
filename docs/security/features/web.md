# Web & input — security self-audit

_XSS, SSRF, SQL injection, path traversal and header handling._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## WEB-XSS — Protected
*Seen in ~114 CVEs of comparable products.* Examples: CVE-2022-4361, CVE-2026-59354, CVE-2026-33758, CVE-2026-77291, CVE-2026-42849.

**Attack.** Put a script into a page through a reflected parameter, a logo or an SVG.

**Our control.** The authorize endpoint does not reflect input into HTML; uploads and logos are handled as data, not markup.

**Where.** `internal/oauth/handler_authorize.go, internal/platform/picture/picture.go`

**Proof.** `TestAttack_OAU_A10_ReflectedInput`, `OAuthAuthorizeHandler_Authorize_PassesQueryParams`

## WEB-SSRF — Protected
*Seen in ~43 CVEs of comparable products.* Examples: CVE-2026-59354, CVE-2026-53513, CVE-2026-77279, CVE-2025-67494, CVE-2026-56739.

**Attack.** Make the server fetch an internal or cloud-metadata address through a webhook, a JWKS/discovery URL, DNS rebinding or a redirect.

**Our control.** Every server-side fetch resolves and validates the IP, refuses private/loopback/metadata ranges, dials the validated IP (not the hostname) and re-checks on each redirect.

**Where.** `internal/platform/security/outbound.go, internal/platform/outbound/policy.go, internal/oauth/client_jwks.go, internal/webhook/deliver.go`

**Proof.** `ClientJWKSResolveAndValidate_DNSRebinding`, `PinnedSafeDialContext_DNSRebinding`, `ValidateResolvedHostSafe`, `ResolveAndValidate_RefusesRestrictedAddresses`

## WEB-SQLI — Protected
*Seen in ~16 CVEs of comparable products.* Examples: CVE-2026-46619, CVE-2025-9943, CVE-2026-63488, CVE-2025-68055, CVE-2025-49378.

**Attack.** Inject SQL through pagination, a filter or a search term.

**Our control.** All queries use parameter binding through GORM; search and pagination inputs are bounded and never concatenated.

**Where.** `internal/*/repository_*.go`

**Proof.** `ClientFilterDTO_RefusesAnOverLongSearch`, `ClientRepository_FindPaginated_SearchMatchesAnyColumnInsideTheTenant`

## WEB-RCE — Protected
*Seen in ~77 CVEs of comparable products.* Examples: CVE-2026-62261, CVE-2026-96760, CVE-2026-62379, CVE-2026-53913, CVE-2026-156976.

**Attack.** Run code through a template, a script mapper or deserialization.

**Our control.** There is no template-from-user, script engine or Go-object deserialization of untrusted input; claim mappers are sanitised.

**Where.** `internal/platform/jwt/reserved_claims.go`

**Proof.** `SanitizeClientClaimMappers`, `IsReservedClaim`

## WEB-PATH — Protected
*Seen in ~69 CVEs of comparable products.* Examples: CVE-2026-33494, CVE-2026-77279, CVE-2026-85394, CVE-2026-160086, CVE-2025-20059.

**Attack.** Read or write a file outside the intended place through a traversal in a path or an upload name.

**Our control.** Uploads are stored by a generated name, not the client's; there is no user-controlled filesystem path.

**Where.** `internal/platform/picture/picture.go`

**Proof.** `GetPictureAccessScope`

## WEB-HEADER — Protected
*Seen in ~71 CVEs of comparable products.* Examples: CVE-2026-63377, CVE-2026-104056, CVE-2026-156981, CVE-2026-76835, CVE-2025-67494.

**Attack.** Poison a link or a cache with a forged Host or X-Forwarded header, or split a response (CRLF).

**Our control.** Links are signed with a fixed host; the trusted-proxy set is explicit; values that reach logs are stripped of CR/LF.

**Where.** `internal/platform/signedurl, internal/platform/middleware/client_ip.go, logging`

**Proof.** `ExtractSecurityContext_NonStringValue`, `CORSOriginResolver_DeniesMalformedOrigins`

