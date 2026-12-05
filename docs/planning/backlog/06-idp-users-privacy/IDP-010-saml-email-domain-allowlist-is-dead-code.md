# IDP-010: SAML "email-domain allow-list" never takes effect — every SAML-asserted email is stored and asserted as verified, for any domain

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_saml.go` (`HandleSAMLResponse`), `internal/idp/saml_provider.go` (`extractSAMLClaims`), `internal/idp/service_federation.go` (`resolveFederatedEmailVerified`) |
| Standard | SAML 2.0 has no email-verification semantics — trust must be explicit; OIDC Core §5.1 (`email_verified` must reflect actual verification) |

## Summary
`HandleSAMLResponse` computes whether the asserted email's domain is on the provider's `email_domains` list and stores the result in `meta.EmailVerified`, and the docs describe this as the control that decides whether a SAML email is verified. But the only consumer, `resolveFederatedEmailVerified`, ignores `EmailVerified` unless `EmailVerifiedPresent` is set — which SAML never sets — and then returns `true` for every SAML provider. So a SAML IdP can assert any email at any domain and the JIT user is created with `is_email_verified=true`, which maintainerd then asserts in its own ID tokens.

## Evidence
The allow-list result is written to a field nobody reads for SAML:
`internal/idp/service_saml.go:165-176`
```go
// F2: a SAML-asserted email is only treated as verified ... when its domain is on the
// provider's configured email_domains allow-list.
if email != "" {
	allowed, domErr := s.emailDomainRepo.FindByProviderID(idp.IdentityProviderID)
	...
	meta.EmailVerified = samlEmailDomainAllowed(email, allowed)
}
```
`extractSAMLClaims` never sets `EmailVerifiedPresent` (`internal/idp/saml_provider.go:347-359`; the field is `json:"-"` in `types.go:206-210`).
The decision function short-circuits to the type:
`internal/idp/service_federation.go:1483-1492`
```go
if meta.EmailVerifiedPresent { return meta.EmailVerified }
if email == "" { return false }
switch idp.ProviderType {
case shared.IDPTypeEnterprise, shared.IDPTypeSAML:
	return true
```
Documentation promising the opposite: `docs/features/federation.md:85` ("For SAML specifically, an asserted email is treated as verified only when its domain is on the provider's configured `email_domains` allow-list") and `:161`; `plan/auth/README.md` "SAML 2.0 SP — … proven-email merge guard".

## Impact / failure scenario
A tenant that connects a partner's / customer's SAML IdP (the classic B2B case the allow-list exists for) lets that IdP mint maintainerd accounts with verified emails at any domain (e.g. `admin@tenant-owner.com`). Relying parties that trust maintainerd's `email_verified` can be taken over; addresses can be pre-hijacked. The configured allow-list gives admins a false sense of control.

## Root cause
The SAML-specific signal was added to `EmailVerified`, but `resolveFederatedEmailVerified` was later changed to key on `EmailVerifiedPresent` (to distinguish "explicit false" from "omitted" for OIDC) and the SAML path was not updated; there is no test asserting the allow-list outcome end-to-end.

## Recommended fix
1. In `HandleSAMLResponse` set `meta.EmailVerifiedPresent = true` together with `meta.EmailVerified = samlEmailDomainAllowed(...)` so the allow-list is authoritative for SAML.
2. Remove the blanket `IDPTypeSAML → true` fallback (keep SAML trust exclusively domain-based), or make it an explicit per-provider `trust_email` setting (see IDP-007).
3. Fix the docs to describe the actual rule.

## Acceptance criteria
- [ ] A SAML assertion with email at a domain not on the provider's `email_domains` creates a user with `is_email_verified=false`.
- [ ] An allow-listed domain yields `true`.
- [ ] maintainerd ID tokens reflect the stored flag.

## Tests to add
- `service_saml_test.go`: JIT via SAML with non-allow-listed domain → created user `IsEmailVerified=false`; allow-listed → `true`.
- `resolveFederatedEmailVerified` table test including SAML present/absent cases.

## Related
- IDP-007 (same trust function; Microsoft multi-tenant).
- IDP-003 (unverified upstream emails feed account-link takeover).

## Fix 2026-11-28
- `HandleSAMLResponse` (`internal/idp/service_saml.go`) now records the allow-list result as an explicit answer: `meta.EmailVerified, meta.EmailVerifiedPresent = samlEmailDomainAllowed(email, allowed), true`. `resolveFederatedEmailVerified` honours it. An allow-listed domain is verified; any other domain is not.
- `resolveFederatedEmailVerified` no longer trusts a SAML email on omission. Only `enterprise` providers keep the trust-on-omission rule, so a SAML email that somehow arrives without the allow-list answer is unverified (fail closed).
- Preserved: JIT of a new SAML user at a non-allow-listed domain still works; it is just unverified, which also means a collision with an existing account is refused instead of offered as a link. OIDC/enterprise/social/Microsoft behaviour is unchanged. The maintainerd ID token reflects the stored flag, which `generateTokens` already reads from the user row.
- Docs: `docs/features/federation.md` email-trust paragraph corrected.
- Tests: `TestResolveFederatedEmailVerified` now covers SAML omitted → false (fails on the old code), SAML present-false → false, and SAML present-true → true. No end-to-end ACS test was added, because there is no signed-SAMLResponse fixture for the ACS path.
