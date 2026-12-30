# SAML 2.0 — security self-audit

_Federated sign-in and single logout with a SAML identity provider._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## SAML-SIG — Protected
*Seen in ~126 CVEs of comparable products.* Examples: CVE-2026-77998, CVE-2025-54419, CVE-2024-45409, CVE-2024-32962, CVE-2022-4361.

**Attack.** Wrap or swap a SAML assertion's signature (XSW), use a comment trick, or present an unsigned response.

**Our control.** The library checks the signed Response before anything else, the assertion's own signature is required, XML-signature-wrapping and comment tricks are rejected, and IdP-initiated SSO is off.

**Where.** `internal/idp/service_saml.go, saml_provider.go (crewjam/saml v0.6.3)`

**Proof.** `HandleSAMLResponse_XMLSignatureWrapping`, `HandleSAMLResponse_SignatureAndBinding`, `HandleSAMLResponse_RequiresBearerSubjectConfirmation`, `SAML_IdPCertificateRollover`

## SAML-XML — Protected
*Seen in ~10 CVEs of comparable products.* Examples: CVE-2024-52596, CVE-2024-52806, CVE-2026-17615, CVE-2024-2374, CVE-2026-66090.

**Attack.** Read internal files or exhaust memory through XML external entities (XXE), a DTD or entity expansion.

**Our control.** The SAML parser does not resolve external entities or DTDs, and inflate is size-bounded.

**Where.** `internal/idp (crewjam/saml), saml_slo.go`

**Proof.** `InflateSAMLMessageRejectsOversizedPayload`, `ParseSAMLLogoutRequest`

## SAML-COND — Protected
*Seen in ~38 CVEs of comparable products.* Examples: CVE-2026-9093, CVE-2026-89042, CVE-2026-9098, CVE-2026-145755, CVE-2026-142239.

**Attack.** Replay a SAML assertion, accept one for the wrong audience/recipient, past its window, or not tied to our request.

**Our control.** Audience restriction is required, InResponseTo is bound to our request, RelayState is signed and single-use, and the exchange code is 60 s and single-use.

**Where.** `internal/idp/service_saml.go, saml_slo.go`

**Proof.** `BuildSAMLServiceProvider_RequiresAudienceRestriction`, `EnforceRelayStateSingleUse_ConcurrentReplay`, `SAMLRelayStateRoundTripCarriesRequestID`, `HandleSAMLResponse_SuccessIssuesABoundOneTimeCode`

