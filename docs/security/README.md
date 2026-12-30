# maintainerd-auth security self-audit

_Last updated 2026-12-31. Covers release v0.2.3 and the current `main`._

## What this is

We cannot afford an independent audit, so this is a **self-audit**: we attacked our own build and measured it against published standards. It is written to be checkable — every claim links to the code and to a test you can run. It makes no claim of being complete or independently certified, and it never says "no vulnerabilities". It says, for each known class of attack against products like ours, what we do about it and how you can verify it.

We do not call this "CVE compliant": a CVE is a single reported flaw in a single product, not a standard to comply with. What we did instead is collect the CVEs of comparable identity servers and login libraries, group them into attack classes, and make sure each class is either prevented, fixed, or does not apply to what we ship — with a test as evidence.

## How the list was built

We cloned the public CVE list (CVEProject/cvelistV5) and selected every published CVE that names an identity product, a login library, or one of our protocols (OAuth, OIDC, SAML, JWT, WebAuthn, DPoP). That left **1,578** CVEs of peer products and libraries (a further set of same-named but unrelated products, 1,398 after removing look-alikes, was read to check no class was missing). We grouped them into ~40 attack classes with a reproducible script. The method, and the script, are in [cve-method.md](cve-method.md). Counts overlap because one CVE can belong to several classes.

## Scope

Only the features this release actually ships. Future features (SCIM, and others) will be audited when they ship, each with its own report. Features we do **not** ship are listed as not-applicable at the end of this page, with the reason.

## Status at a glance

| Feature | Attack classes | Fixed in this audit |
|---|---|---|
| [OAuth 2.0 / OpenID Connect](features/oauth.md) | 10 | OAU-CLIENTAUTH, OAU-REFRESH, OAU-DEVICE, OAU-DPOP |
| [Tokens (JWT)](features/jwt.md) | 4 | JWT-ALG |
| [SAML 2.0](features/saml.md) | 3 | — |
| [Upstream federation](features/federation.md) | 1 | FED-LINK |
| [Multi-factor & passkeys](features/mfa.md) | 3 | MFA-BRUTE |
| [Passwords & recovery](features/password.md) | 4 | PWD-RESET, PWD-BRUTE |
| [Sessions](features/session.md) | 2 | — |
| [Permissions & tenants](features/authorization.md) | 2 | — |
| [Registration & accounts](features/accounts.md) | 1 | — |
| [Web & input](features/web.md) | 6 | — |
| [Platform](features/platform.md) | 4 | — |

## What this audit fixed

Each of these was a working attack on a test copy of the shipped code, now closed and kept closed by a test. None was ever run against the live demo.

- **OAU-CLIENTAUTH** — A no-secret (public) client could start a CIBA backchannel request and make the server email users / learn who exists.  
  Proof: `AuthenticateOAuthClient_UnsupportedAuthMethod`
- **OAU-REFRESH** — A rotated refresh token used many times at once could fork a second session.  
  Proof: `TestAttack_OAU_A06_RefreshTokenMisuse`
- **OAU-DEVICE** — CIBA accepted a client that could not authenticate; approval mails to one user were uncapped.  
  Proof: `OAuthCIBAService_Initiate`
- **OAU-DPOP** — A single DPoP proof replayed many times at once was accepted more than once; RSA proof keys had no minimum size; the replay memory was shorter than the proof's allowed clock skew.  
  Proof: `TestAttack_OAU_A11_ParallelProofReplay`, `TestDPoPNonce_ReplayAtTheTokenEndpoint`
- **JWT-ALG** — A JOSE "crit" header was ignored on our own tokens, client assertions and DPoP proofs.  
  Proof: `OAuthDiscoveryHandler_JWKSPublishesActiveRows`
- **FED-LINK** — An upstream sign-in token kept single-use by hashing its text could be re-spelled and exchanged again.  
  Proof: `FederationServiceProvisionUser_UnverifiedEmailCollisionRefusesLink`
- **MFA-BRUTE** — One-time and backup codes could be guessed in parallel faster than the limit.  
  Proof: `TestAttack_MFA_A01_ParallelCodeGuesses`
- **PWD-RESET** — A reset or sign-in link left in an old mailbox still worked after an email or password change.  
  Proof: `ForgotPasswordService_SendPasswordResetEmail_TimingDoesNotRevealExistence`
- **PWD-BRUTE** — Passwords could be guessed in parallel faster than the lockout (the CVE-2024-4629 class).  
  Proof: `TestAttack_PWD_A01_ParallelPasswordGuesses`

## Features we do not ship (not applicable)

| Not shipped | Why |
|---|---|
| LDAP / Active Directory bind | No LDAP connector in this release. |
| UMA 2.0 / resource registration | Not implemented. |
| Groovy / JavaScript authenticator scripts | No scripting engine; claim mappers are data only. |
| Java object deserialization | The server is Go; no Java/Groovy gadget surface. |
| Fine-grained authorization as a service (FGA) | Permissions are role/tenant scoped, not an external policy engine. |
| Kerberos / SPNEGO | Not implemented. |
| SCIM provisioning | Planned for a later release; it will get its own audit then. |

## Standards
See [standards.md](standards.md) for how we map to OWASP ASVS 5.0, the OWASP API Security Top 10, OWASP Top 10, RFC 9700 (OAuth 2.0 BCP), RFC 8725 (JWT BCP), NIST SP 800-63B and the CWE Top 25.

## Running the proof
```
# unit and service tests
go test ./internal/...
# the attack suite against real Postgres and Redis
go test -tags integration ./tests/integration
```
The attack tests are the files named `tests/integration/attack_*_test.go`.

