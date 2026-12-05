# IDP-001: Federated sign-in resolves users by provider *slug* + `sub`, so an upstream IdP can sign in as any user of another IdP with the same slug — including every built-in (system) account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go`, `internal/idp/service_federated_principal.go`, `internal/idp/service_saml_slo.go`, `internal/app/adapters_idp.go` |
| Standard | OIDC Core 1.0 §2 / §5.7 (`sub` is unique only per `iss`; the stable key is `iss`+`sub`); OWASP ASVS V2/V3 (account takeover) |

## Summary
Every federated flow looks up an existing external identity by `(tenant_id, provider, sub)`, where `provider` is the vendor **slug** (`maintainerd`, `auth0`, `cognito`, `saml`, …), not the configured identity provider. Two IdPs in one tenant can share a slug, and the built-in system identities of *every* local user also use the slug `maintainerd`. A token from IdP **P** whose `sub` equals a user's subject at IdP **A** (or a user's built-in system `sub`) therefore resolves to that user, and `/federation/token` and Mode B mint/authorize as them. The most direct case is a tenant that federates "another organization's Maintainerd instance" (a console-supported enterprise connection): that upstream can impersonate any local user, including tenant admins.

## Evidence
Lookup key is the slug, never `identity_provider_id`:
`internal/app/adapters_idp.go:64-70`
```go
func (r *idpUserIdentityRepo) FindByTenantProviderAndSub(tenantID int64, provider, sub string) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	err := r.DB().Where("tenant_id = ? AND provider = ? AND sub = ?", tenantID, provider, sub).First(&identity).Error
```
`/federation/token` (public, unauthenticated) accepts whatever row that returns and then mints tokens for the **built-in** identity of the matched user — no check that `existing.IdentityProviderID == idp.IdentityProviderID`:
`internal/idp/service_federation.go:410-420, 439-450, 487`
```go
existing, err := txUserIdentityRepo.FindByTenantProviderAndSub(idp.TenantID, idp.Provider, externalSub)
...
if existing != nil {
	user, err = txUserRepo.FindByID(existing.UserID)
	...
	_ = s.refreshMetadata(tx, existing, meta)   // also overwrites the victim row's metadata
...
defaultIdentity, err := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(user.UserID, systemIDPID)
internalSub = defaultIdentity.Sub
...
return s.generateTokens(ctx, internalSub, user, client)
```
Mode B resolver does the same (`internal/idp/service_federated_principal.go:80-89, 102-113`).

Built-in identities share the `maintainerd` slug with an external "maintainerd" enterprise IdP:
- `internal/idp/service_federation.go:1646-1653` — system identity created with `Provider: shared.ProviderMaintainerd`, `Sub: uuid.New().String()`.
- `internal/idp/validation_provider.go:404` — provider `maintainerd` may be `system` **or** `enterprise` ("an external, self-hosted Maintainerd instance").
- `web/console/src/components/provider-config/providerConfigSchemas.ts:401-406` — console offers it as an enterprise connection to "ANOTHER organization's self-hosted Maintainerd instance".
- Other slugs (`auth0`, `cognito`, `gitlab`, `saml`, …) are not unique per tenant either — only `(tenant_id, issuer)` is unique (`016_create_identity_providers_table.go`).

The `(tenant_id, sub)` unique constraint (`030_create_user_identities_table.go:82`) prevents *inserting* a colliding sub but does nothing for the *lookup*; the migration comment itself describes this attack class.

Causal chain (external Maintainerd instance P federated into tenant T):
1. Victim V's built-in `sub` is the `sub` claim in every token maintainerd issues to V's clients and in `/userinfo` — any RP P operates in front of tenant T sees it.
2. P (attacker-controlled issuer) signs an ID token `{iss: P, aud: <P provider_client_id>, sub: <V's built-in sub>}`; it passes `validateOIDCToken` because it *is* P's token.
3. `POST /federation/token {provider_identifier: P, client_id: <any client connected to P>, external_token}` → lookup `(T, "maintainerd", V-sub)` hits V's **system** identity → tokens for V.
4. If the client is also connected to the system IdP (normal: password + "Sign in with Partner"), those tokens are accepted by every maintainerd API as V (account email/password change → permanent takeover).

Partial/accidental guards: the broker (`service_federation.go:1271-1274`), SAML ACS (`service_saml.go:224-227`) and `/federation/oauth2/callback` (`:633-635`) subsequently require an identity of the matched user **at this IdP** and fail with a 500 — so they fail closed only by accident, and still run `refreshMetadata` before failing (rolled back). SAML IdP-initiated SLO has no such guard: `service_saml_slo.go:269` resolves `NameID` the same way, so a second SAML IdP can sign a LogoutRequest that revokes all sessions of a user of the first SAML IdP.

## Impact / failure scenario
- Full account takeover of any user (including tenant owners/admins) in a tenant that federates any upstream whose `sub` values the upstream operator controls and that shares a slug with another identity source — e.g. a partner's Maintainerd instance, a second Auth0/Cognito tenant (B2B "bring your own IdP"), or a second SAML IdP (session-revocation DoS via SLO).
- Cross-organization: the attacker is the operator of a *different* organization's IdP, which is exactly the trust boundary federation must enforce.
- Victim's identity metadata is silently overwritten with attacker claims.

## Root cause
Identities are keyed and looked up by the vendor slug instead of the configured IdP (`identity_provider_id`, i.e. the issuer). `sub` is only unique per issuer (OIDC Core §2), so `(tenant, slug, sub)` is not an identity key. The repository even exposes the correct method (`FindByUserIDAndIdentityProviderID`) but the resolver never constrains the match to the IdP that authenticated the user.

## Recommended fix
1. Add `FindByIdentityProviderAndSub(identityProviderID, sub)` and use it in every federation lookup: `ExchangeExternalToken`, `ExchangeOAuth2Code`, `ResolveBrokerUser`, `HandleSAMLResponse`, `resolveFederatedPrincipal`, `attachResolvedIdentity`, `resolveExistingUserIdentity`, `resolveSAMLLogoutSubject`, `handleIDPInitiatedSAMLLogout`, and `accountLinkIdentityLinker.FindLinkedUserID` (pass the IdP id through `AccountLinkRequest.IdentityProviderID`).
2. Defense in depth: after any lookup assert `existing.IdentityProviderID == idp.IdentityProviderID` and that the matched identity is not the tenant's system identity; refuse otherwise.
3. Change the uniqueness to `UNIQUE (identity_provider_id, sub)` (edit migration 030 in place per repo rules) so two IdPs can legitimately emit the same `sub` (e.g. two SAML IdPs using email NameIDs) without the current cross-IdP conflict, and drop the slug from the key entirely. Consider storing `iss` on the identity row for audit.
4. Never call `refreshMetadata` on a row that belongs to a different IdP.

## Acceptance criteria
- [ ] A token from IdP P whose `sub` equals a user's built-in `sub` or a user's `sub` at IdP A (same slug) never resolves to that user in any federation flow (token exchange, OAuth2 callback, broker, SAML ACS, Mode B, SLO, link).
- [ ] Identity lookups take an `identity_provider_id`, not a slug.
- [ ] Two IdPs in the same tenant can each own an identity with the same `sub` value.
- [ ] `docs/features/federation.md` describes the real key.

## Tests to add
- `service_federation_test.go`: tenant with system IdP + enterprise `maintainerd` IdP P; `ExchangeExternalToken` with P token whose `sub` = existing built-in sub → must not return tokens for that user (expect JIT/collision path or refusal).
- Same for two `auth0` IdPs (A, B): B token with A-user's sub.
- `service_federated_principal_test.go`: same two cases for `ResolvePrincipal`.
- `service_saml_slo_test.go`: LogoutRequest signed by SAML IdP B with NameID of a SAML-IdP-A user → no sessions revoked.
- Repository test for the new `(identity_provider_id, sub)` key.

## Related
- TST-004 / TST-005 (area 11) — bearer-federation and upstream OIDC login paths have no coverage of this class.
- IDP-004 (cross-tenant raw-token link writes identities into the wrong tenant — same lookup family).
- IDP-003 (account-link confirm uses the same slug-keyed `FindLinkedUserID`).
- Area 01 (JWT/middleware chain) owns `MultiIssuerAuthMiddleware` itself; this ticket covers only the resolver's identity matching.

## Fix 2026-11-28
**Changed.** Every federation lookup now keys on the IdP that issued the identity, not the vendor slug.
- `idp.UserIdentityRepository.FindByTenantProviderAndSub` is replaced by `FindByIdentityProviderAndSub(tenantID, identityProviderID, sub)` (`internal/idp/deps.go`, adapter in `internal/app/adapters_idp.go`; tenant is kept so the `(tenant_id, sub)` unique index serves the query).
- Used by `ExchangeExternalToken`, `ExchangeOAuth2Code`, `ResolveBrokerUser`, `HandleSAMLResponse`, `resolveFederatedPrincipal`, `resolveExistingUserIdentity`, `resolveSAMLLogoutSubject` and IdP-initiated SLO.
- `attachResolvedIdentity` checks the uniqueness key `(tenant, sub)` and treats a row from another user **or another IdP** as already taken.
- Because the lookup only matches rows of the authenticating IdP, `refreshMetadata` can no longer touch another IdP's row. A colliding sub now goes to `provisionUser`, where the existing `(tenant_id, sub)` conflict returns "subject already in use by another identity provider" (409), or the JIT refusal.
- `docs/features/federation.md` describes the real key.

**Not done, by design: `UNIQUE (identity_provider_id, sub)` (recommendation 3 / third acceptance criterion).** Maintainerd's own tokens carry an identity's `sub`, and `FindBySubAndClientID` resolves them by `(tenant, sub)` (`internal/user/repository_user.go`). Two rows with the same sub in one tenant would make that ambiguous, so `(tenant_id, sub)` stays unique.

**Left as is:** `accountLinkIdentityLinker.FindLinkedUserID` (`internal/app/adapters_authn_account_link.go`) still uses the slug, because its interface is in `internal/authn`, which is outside this change. It fails closed: a sub that matches another user gives 409, and any other row with that sub makes the insert fail on `(tenant_id, sub)`.

**Tests** (each fails without the fix; shown with `go test -overlay` and a slug-keyed copy of the lookups):
- `TestFederationService_SubFromAnotherIdPDoesNotResolveThatUser`: an external `maintainerd` IdP sends a built-in sub (token exchange), and a second `auth0` IdP sends a user's sub from the first `auth0` IdP (Mode B).
- `TestHandleSAMLSingleLogout_IDPInitiated/NameID_of_another_SAML_IdP's_user_revokes_nothing`.
