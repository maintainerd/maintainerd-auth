# Upstream federation — security self-audit

_Signing in through Google, Microsoft, Okta and other OpenID providers, and exchanging their tokens._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

**Fixed in this audit:** FED-LINK.

## FED-LINK — Fixed in this audit
*Seen in ~357 CVEs of comparable products.* Examples: CVE-2025-54419, CVE-2024-45409, CVE-2026-67330, CVE-2025-47949, CVE-2026-76187.

**Attack.** Take over an account by signing in through an upstream provider that merely claims the victim's email, replay or re-encode an upstream token, nOAuth, or a tenant mix-up.

**Our control.** A collision with an existing account is never merged silently: an unverified upstream email is routed to a browser-bound account-link confirmation; Microsoft email is trusted only via xms_edov; upstream tokens are single-use by their verified claims; the azp/aud and issuer are checked and a match in more than one tenant is refused.

**Where.** `internal/idp/service_federation_jit.go, service_federation_exchange.go, service_federated_principal.go, service_federation_oidc.go`

**Proof.** `FederationServiceProvisionUser_UnverifiedEmailCollisionRefusesLink`, `FederationService_MicrosoftEmailTrust`, `FederationService_ExchangeExternalToken_OptInAndReplay`, `FederationService_SubFromAnotherIdPDoesNotResolveThatUser`, `ValidateOIDCToken_Refusals`

