# Tokens (JWT) — security self-audit

_How access, ID and refresh tokens are signed, verified and revoked._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

**Fixed in this audit:** JWT-ALG.

## JWT-ALG — Fixed in this audit
*Seen in ~127 CVEs of comparable products.* Examples: CVE-2026-77998, CVE-2025-54419, CVE-2024-45409, CVE-2024-32962, CVE-2025-47949.

**Attack.** Forge a token with alg none, swap RS256 for HS256 against the public key, or smuggle a key in the header (jwk/jku/x5u).

**Our control.** Only RS256/PS256 are accepted, the key comes from the server's own key set by kid (never from the token header), and a critical header is refused.

**Where.** `internal/platform/jwt/jwt.go (validateToken), critical.go, token_type.go`

**Proof.** `OAuthDiscoveryHandler_JWKSPublishesActiveRows`, `SigningKeySet_SharedAcrossReplicasAndRestarts`

## JWT-CLAIMS — Protected
*Seen in ~136 CVEs of comparable products.* Examples: CVE-2026-9097, CVE-2026-9093, CVE-2026-53913, CVE-2026-104056, CVE-2026-33757.

**Attack.** Present a token for the wrong audience or issuer, an expired one, an ID token used as an access token, or an access token used as a session.

**Our control.** Issuer is matched exactly to this server, expiry is required, the token type is checked at each use (access vs id vs refresh), and a token with no session claim is not a session.

**Where.** `internal/platform/jwt/jwt.go (validateTokenClaims), token_type.go, internal/platform/middleware/multi_issuer_middleware.go`

**Proof.** `OAuthUserInfoHandler_UserInfo_MatchesIDTokenClaims`, `SessionlessGrants_IDTokenAndRefreshToken`, `IDTokenCarriesTheSessionID`

## JWT-KEY — Protected
*Seen in ~35 CVEs of comparable products.* Examples: CVE-2025-34063, CVE-2024-32962, CVE-2026-90942, CVE-2026-57580, CVE-2026-109372.

**Attack.** Sign a token with a default, weak or leaked key.

**Our control.** Keys are generated at setup, never defaulted; key strength is validated; a compromised key can be disowned across replicas and rotation keeps old keys only until tokens expire.

**Where.** `internal/platform/jwt/jwt.go (validateKeyStrength), internal/oauth/service_signing_key.go`

**Proof.** `KeyRotationService_DisownedKeyStopsEverywhere`, `RotateIfDue_OverlapWindows`, `ReencryptSigningKeys`

## JWT-DOS — Protected
*Seen in ~40 CVEs of comparable products.* Examples: CVE-2025-65015, CVE-2026-134830, CVE-2026-142242, CVE-2025-25293, CVE-2023-6563.

**Attack.** Exhaust memory or CPU with a huge token, a deeply nested one, or a compression bomb.

**Our control.** Request bodies are size-limited; fetched JWKS documents are capped; the SAML inflate path rejects oversized payloads.

**Where.** `internal/platform/middleware (RequestSizeLimitMiddleware), internal/oauth/client_jwks.go, internal/idp/saml_slo.go`

**Proof.** `ClientKeySets_BodyLimit`, `InflateSAMLMessageRejectsOversizedPayload`, `ClientKeySets_SlowLorisTimesOut`

