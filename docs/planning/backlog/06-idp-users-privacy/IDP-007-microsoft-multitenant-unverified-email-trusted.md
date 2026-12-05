# IDP-007: Microsoft Entra multi-tenant (`common`/`organizations`) logins trust the mutable, unverified `email` claim as verified ("nOAuth"), and any Entra tenant on the internet may sign in

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`resolveFederatedEmailVerified`, `validateMicrosoftMultiTenantIssuer`, `generateTokens`), `web/console/src/components/provider-config/providerConfigSchemas.ts` |
| Standard | Microsoft identity platform guidance (do not use `email`/`preferred_username` for authorization; key on `oid`+`tid`/`sub`; `xms_edov`); OIDC Core §5.7 (claim stability); "nOAuth" (Descope, 2023) |

## Summary
Microsoft v2 ID tokens never carry `email_verified`, and their `email` claim is a directory attribute any Entra tenant admin can set to any address without proving ownership. When `email_verified` is absent, the server treats the email as verified for every provider whose `provider_type` is `enterprise` — and the console registers Microsoft as `enterprise` by default. The server also explicitly supports the multi-tenant `common`/`organizations` authorities, where *any* Entra tenant's users are accepted (the only issuer check is that `iss` matches the token's own `tid`). Result: an attacker who creates a free Entra tenant can JIT-provision an account whose email is `ceo@victim.com` with `is_email_verified=true`, and maintainerd's ID tokens then assert `email_verified: true` for that address to every relying party.

## Evidence
Omitted `email_verified` → trusted for enterprise/SAML types:
`internal/idp/service_federation.go:1482-1495`
```go
func resolveFederatedEmailVerified(idp *IdentityProvider, email string, meta IdentityMetadata) bool {
	if meta.EmailVerifiedPresent { return meta.EmailVerified }
	if email == "" { return false }
	switch idp.ProviderType {
	case shared.IDPTypeEnterprise, shared.IDPTypeSAML:
		return true
```
Microsoft is registered as `enterprise` by the console:
`web/console/src/components/provider-config/providerConfigSchemas.ts:429-430` → `microsoft: { kind: "enterprise", …`

Multi-tenant authorities are accepted and validated only for internal consistency, not for *which* tenant:
`internal/idp/service_federation.go:1388-1400, 1408-1409`
```go
var microsoftMultiTenantIssuer = regexp.MustCompile(
	`^https://login\.(microsoftonline\.com|…)/(common|organizations|consumers)/v2\.0/?$`)
...
expected := "https://" + authority + "/" + tid + "/v2.0"
if strings.TrimRight(tokenIssuer, "/") != expected { … }   // any tid is fine
```
The flag is persisted on JIT (`service_federation.go:1588`) and emitted in every ID token (`:1880-1886`, `EmailVerified: user.IsEmailVerified`).

Causal chain:
1. Tenant configures "Sign in with Microsoft" using `…/common/v2.0` (or `/organizations/`), JIT on, type `enterprise` (console default).
2. Attacker creates an Entra tenant, creates user with `mail = alice@victim.com` (no verification).
3. Attacker signs in → `email = alice@victim.com`, no `email_verified` → `IsEmailVerified=true`.
4. If no local account has that email: a new account is created and maintainerd tokens say `email: alice@victim.com, email_verified: true` → any RP that links/authorizes by verified email is taken over. If a local account exists, the collision path offers account linking to the attacker (see IDP-003).

## Impact / failure scenario
Account takeover at downstream relying parties that trust maintainerd's `email_verified` (very common), pre-account-hijacking of addresses that later register, and a ready-made unverified-email source for IDP-003. Additionally, with `common`/`organizations` any of the millions of Entra tenants can create accounts in a tenant that probably intended "employees of our Entra tenant only".

## Root cause
Email trust is keyed on the coarse `provider_type`, not on whether the upstream actually proves address ownership. Multi-tenant Microsoft is not a "single-organization trust anchor" (the stated rationale in the function comment), but is classified and defaulted as one; and there is no tenant (`tid`) allow-list.

## Recommended fix
1. Never infer `email_verified=true` for Microsoft unless the token proves it: honor the optional `xms_edov` (email domain owner verified) claim, or require the email domain to be on the provider's `email_domains` list (HRD domains) for that tenant; otherwise `false`.
2. For multi-tenant authorities add an `allowed_tenant_ids` (`tid`) allow-list on the provider; reject tokens whose `tid` is not listed (empty list = reject, explicit `*` to allow any).
3. More generally, replace "type == enterprise ⇒ trusted" with an explicit per-provider admin setting `trust_email` (default off), mirroring Keycloak's "Trust Email" and Auth0's behavior of only passing through upstream `email_verified`.
4. Document in the console that Microsoft `common` admits any Entra tenant.

## Acceptance criteria
- [ ] A Microsoft token without `email_verified`/`xms_edov` never yields `is_email_verified=true` unless its domain is admin-verified for that provider.
- [ ] A multi-tenant Microsoft provider rejects tokens from `tid` values not on its allow-list.
- [ ] Existing users JIT-provisioned this way are reported (one-off query) so admins can review.

## Tests to add
- `service_federation_test.go` (`resolveFederatedEmailVerified`): microsoft/enterprise, no `email_verified`, domain not listed → false; with `xms_edov=true` → true.
- `validateMicrosoftMultiTenantIssuer`: `tid` not in allow-list → Unauthorized.
- `provisionUser` with a multi-tenant Microsoft IdP → `IsEmailVerified=false`.

## Related
- IDP-010 (same function: SAML domain allow-list is dead code).
- IDP-003 (unverified upstream email drives the link-CSRF takeover).
- IDP-013 (username derived from untrusted display name).

## Fix 2026-11-28
**Changed (recommendation 1).**
- `resolveFederatedEmailVerified` never trusts an omitted `email_verified` for a `microsoft` provider, whatever its `provider_type`.
- `extractMetadata` reads Microsoft's optional `xms_edov` (email domain owner verified) claim when `email_verified` is absent, so an Entra app that emits `xms_edov=true` still gets verified emails.
- Through IDP-003, an unverified Microsoft email that matches an existing account no longer offers an account link.
- Other enterprise and SAML providers are unchanged.

**Left open.**
- Recommendation 2 (`allowed_tenant_ids` for `common`/`organizations`) needs a new provider setting, a migration and console UI. It also needs a product decision: empty list = reject would break every existing multi-tenant setup.
- Recommendation 3 (a per-provider `trust_email` setting), 4 (console note), and the one-off report query.

**Test** (fails without the fix): `TestFederationService_MicrosoftEmailTrust`, covering no `xms_edov` (false), `xms_edov=true` (true), `xms_edov=false` (false), and Okta enterprise still trusted.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 2, branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** A Microsoft provider's config takes `allowed_tenant_ids` (Entra tenant GUIDs, or `*`). `checkMicrosoftTenantAllowed` (`internal/idp/service_federation.go`) runs after every ID-token validation (token exchange, raw-token link, broker callback, Mode B): for a `common`/`organizations` issuer the token's `tid` must be listed, an empty list refuses every tenant, `*` admits any. A single-tenant issuer is unaffected (its `iss` already pins the tenant). Validation accepts the key only for `microsoft` and only GUIDs or `*`. The console's Microsoft form has an "Allowed tenant IDs" list field that says `common` admits any Entra tenant (recommendation 4).
**Behaviour change.** An existing Microsoft provider on a `common`/`organizations` issuer refuses every login until an admin lists tenant IDs (or `*`). That is the ticket's fail-closed choice.
**Tests** (new helper; fail to build without it): `TestCheckMicrosoftTenantAllowed`, `TestValidateExternalProviderConfig_AllowedTenantIDs`.
**Not done.** Recommendation 3 (a general per-provider `trust_email` setting) is a broader design change. One-off review query for acceptance 3: `SELECT u.user_id, u.email FROM users u JOIN user_identities ui ON ui.user_id = u.user_id JOIN identity_providers ip ON ip.identity_provider_id = ui.identity_provider_id WHERE ip.provider = 'microsoft' AND u.is_email_verified AND ui.provisioning_source = 'jit';`

## Fix 2026-11-28 (owner decision, commit `ea79b88b`)
**Changed.** `allowed_tenant_ids` is an optional restriction. A Microsoft provider on the `common`/`organizations` issuer admits any Entra tenant by default, as Auth0 and Keycloak do: `validateMicrosoftMultiTenantIssuer` requires the token's `iss` to equal the `{tenantid}` template filled with its own `tid` (GUID), and the email stays unverified without `xms_edov`. When the list is set, only those tenants (or `*`) are admitted. This replaces the fail-closed "empty list refuses every tenant" rule above. Console text and `docs/features/federation.md` updated.
**Tests:** `TestCheckMicrosoftTenantAllowed` (no list admits; a list restricts; fails with the old empty-refuses rule), and the existing issuer-template checks in `service_federation_test.go` (tid mismatch, missing or non-GUID tid refused).
