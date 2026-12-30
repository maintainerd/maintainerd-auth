# Standards mapping

How maintainerd-auth maps to the published standards engineers ask about. This
is a self-assessment, not a certification. Each row says where the control
lives and, where a requirement is only partly met or not met, says so plainly.
"Proof" names a test in this repository.

## OWASP ASVS 5.0

We assess against the chapters that apply to an identity provider. The count is
the chapter's requirements in ASVS 5.0.0; "n/a" chapters are noted with why.

| Chapter | Where we meet it | Notes |
|---|---|---|
| V1 Encoding & Sanitization (30) | Output is JSON by default; the authorize endpoint does not reflect input into HTML; claim mappers are sanitized (`SanitizeClientClaimMappers`). | Met for the surfaces we render. |
| V2 Validation & Business Logic (13) | Every request DTO has a `Validate()` with bounded lengths; single-use and rate limits enforce business rules. | Met. |
| V3 Web Frontend Security (31) | CSRF on cookie auth, security headers (HSTS, framing), CORS resolved from registered origins. | The hosted login UI is a separate app; this covers the API's headers. |
| V4 API & Web Service (16) | REST + gRPC with per-route permission guards; content-type and body-size limits. | Met. |
| V5 File Handling (13) | Uploads stored by generated name, size-bounded, served as data. | Only logos/pictures are accepted. |
| V6 Authentication (47) | Password KDF with policy (argon2id), lockout, MFA (TOTP/SMS/email/WebAuthn/backup), breach check, step-up. | Breach check (HIBP) is best-effort and fails open by design; stated in code. |
| V7 Session Management (19) | Server-side sessions, idle/absolute limits, logout denylists the token, revoke-on-change. | Met. |
| V8 Authorization (13) | Role/permission guards proved seeded by a source-scanning test; tenant isolation on every query. | Met. |
| V9 Self-contained Tokens (7) | RS256/PS256 only, key by kid from our key set, exact issuer, expiry required, `crit` refused. | Met (hardened in this audit). |
| V10 OAuth & OIDC (36) | PKCE required, exact redirect match, DPoP, PAR, single-use codes, refresh rotation, token exchange bound to subject. | Met; FAPI-specific items are out of scope and marked in conformance. |
| V11 Cryptography (24) | KDF bounded, keys generated at setup and rotatable, at-rest encryption bound to purpose+tenant. | Met. |
| V12 Secure Communication (12) | Outbound TLS verification never disabled; SSRF guard on every fetch. | Met. |
| V13 Configuration (21) | Secure-by-default (APP_ENV defaults to production), no default admin password, one-time setup gate. | Met. |
| V14 Data Protection (13) | Secrets never logged; audit rows carry no password material; export excludes secrets. | Met. |
| V15 Secure Coding & Architecture (21) | Fail-closed on the credential path; the internal plane refuses to boot half-wired. | Met. |
| V16 Logging & Error Handling (17) | Durable auth-event and management-audit logs; operational logs strip CR/LF and secrets. | Met. |
| V17 WebRTC (12) | — | Not applicable: no WebRTC. |

## OWASP API Security Top 10 (2023)

| # | Item | Control | Proof |
|---|---|---|---|
| API1 | Broken object level authorization | Tenant + resource scoping on every query | `TestRootIT_AdministersAnotherTenant` |
| API2 | Broken authentication | KDF, lockout gate, MFA, token binding | `TestAttack_PWD_A01_ParallelPasswordGuesses` |
| API3 | Broken object property level authorization | DTOs never mass-assign; secrets never read back | `IdpResult_NeverExposesSecret` |
| API4 | Unrestricted resource consumption | Per-IP/tenant rate limits, bounded hashing, body limits | `LoginPublic_RateLimited` |
| API5 | Broken function level authorization | Per-route permission guards proved seeded | `route_authz_table_test.go` |
| API6 | Unrestricted access to sensitive business flows | CIBA/device approval bound and capped | `TestOAuthCIBAService_Initiate` |
| API7 | SSRF | Resolve-and-validate on every outbound fetch | `ClientJWKSResolveAndValidate_DNSRebinding` |
| API8 | Security misconfiguration | Secure defaults, no debug surface, boot refuses half-wiring | `OAuthInternalRouteWithRegistration_NilHandlerRefusesToMount` |
| API9 | Improper inventory management | Public vs control-plane split; discovery omits control-plane endpoints | `PublicDiscoveryOmitsControlPlaneOnlyEndpoints` |
| API10 | Unsafe consumption of third-party APIs | Upstream tokens validated, single-use, SSRF-guarded | `FederationService_ExchangeExternalToken_OptInAndReplay` |

## RFC 9700 — OAuth 2.0 Security Best Current Practice

| Requirement | Control | Proof |
|---|---|---|
| Exact redirect-URI matching | Registered-URI exact match on every path | `OAuthAuthorizeService_validateRedirectURI` |
| PKCE for authorization code | S256 required, no downgrade | `ExchangeAuthorizationCode_PKCEDowngradeRefused` |
| One-time code, replay revokes tokens | Atomic redemption + family revoke | `CodeReplay_RevokesOnlyTheFamilyTheCodeMinted` |
| Refresh-token rotation / reuse detection | Single-use rotation, family revoke, race-safe claim | `ExchangeRefreshToken_ReuseRevokesFamily` |
| `iss` in the authorization response (RFC 9207) | Issued and checked | `Discovery_MetadataMatchesBehaviour` |
| Sender-constrained tokens (DPoP) | Bound token + single-use proof | `TestAttack_OAU_A11_ParallelProofReplay` |

## RFC 8725 — JSON Web Token Best Current Practice

| Requirement | Control | Proof |
|---|---|---|
| Reject `alg: none`, restrict algorithms | RS256/PS256 only | `validateToken` (internal/platform/jwt) |
| Key by `kid` from the server, not the token header | key set lookup only | `OAuthDiscoveryHandler_JWKSPublishesActiveRows` |
| Validate issuer, audience, expiry | Exact issuer, required expiry, type check | `OAuthUserInfoHandler_UserInfo_MatchesIDTokenClaims` |
| Refuse unknown critical headers | `RefuseCritical` | fixed in this audit |

## NIST SP 800-63B (authenticator assurance)

| Area | Control | Note |
|---|---|---|
| Memorized-secret strength & breach check | Policy KDF + HIBP range check | HIBP fails open; stated |
| Rate limiting / throttling | Per-account lockout + attempt gate | Met |
| Look-up secrets (backup codes) | Single-use, hashed, rate-limited | Met |
| OTP authenticators | Single-use step, bounded window | Met |
| Reauthentication / session | Idle + absolute limits, step-up | Met |

## OWASP Top 10 (2021) and CWE Top 25

The web and platform pages cover A01 (access control), A02 (crypto), A03
(injection), A04 (insecure design — fail-closed credential path), A05
(misconfiguration), A07 (identification & authentication), A08 (integrity —
token signing), A09 (logging), A10 (SSRF). The CWE Top 25 entries that apply to
an identity provider (CWE-287 auth, CWE-862/863 authorization, CWE-918 SSRF,
CWE-79 XSS, CWE-89 SQLi, CWE-352 CSRF, CWE-639 IDOR, CWE-294 replay, CWE-307
brute force) each map to a feature page above with a proving test.
