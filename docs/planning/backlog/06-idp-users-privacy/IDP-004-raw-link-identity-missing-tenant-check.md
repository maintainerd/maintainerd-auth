# IDP-004: `POST /account/identities/link` attaches an identity from *any tenant's* IdP to the caller, letting a user of tenant A get into tenant B's closed directory

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28: final mint traced in code, not run) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`LinkIdentity`, `attachResolvedIdentity`), `internal/idp/handler_federation.go` |
| Standard | OWASP ASVS V4.2 (IDOR / tenant isolation); OWASP API1:2023 BOLA |

## Summary
The raw-token link endpoint resolves the provider by its globally unique identifier and never checks that it belongs to the caller's tenant (nor that it is active). The new `user_identities` row is written with the **provider's** tenant and the **caller's** user id, i.e. a tenant-A user gets an identity inside tenant B. Every later federated login at tenant B with that upstream identity resolves to the tenant-A user, bypassing tenant B's `allow_jit_provisioning=false`, `self_registration_enabled=false`, invite-only onboarding and blocked domains. The OAuth-redirect variant of the same feature (`StartIdentityLink`) has exactly the tenant check this path lacks.

## Evidence
No tenant or status check before attaching:
`internal/idp/service_federation.go:663-673, 685`
```go
idp, err := s.idpRepo.FindByIdentifier(req.ProviderIdentifier)   // global lookup
if err != nil || idp == nil { return nil, apperror.NewNotFound("identity provider not found") }
cfg, err := buildOIDCConfig(idp)
...
claims, err := idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), req.ExternalToken)
if err != nil {
	return nil, apperror.NewUnauthorized("external token validation failed: " + err.Error())
}
...
return s.attachResolvedIdentity(ctx, userID, idp, externalSub, meta)
```
Row written with the provider's tenant:
`internal/idp/service_federation.go:712-718`
```go
identity := &UserIdentity{
	UserID:             userID,          // caller (tenant A)
	TenantID:           idp.TenantID,    // provider's tenant (B)
	IdentityProviderID: idp.IdentityProviderID,
```
The sibling flow does check: `internal/idp/service_identity_link.go:84-89` ("Without the tenant check a user could enumerate and link a provider from another tenant.").

Downstream: `ResolveBrokerUser` at tenant B finds `(B, provider, sub)` → tenant-A user (`service_federation.go:1253-1262`), finds that user's identity at B's IdP (`:1271`), creates a session (`:1322`) and the broker issues an authorization code for B's client with the tenant-A `UserID` (`internal/oauth/service_broker.go:428`; `issueAuthorizationCode` at `service_authorize.go:934-958` sets `TenantID: client.TenantID` without comparing it to the user's tenant). `FindBySubAndClientID` only requires `clients.tenant_id = user_identities.tenant_id` (`internal/user/repository_user.go:211-240`), which the injected row satisfies.

How the attacker gets an ID token for B's upstream client: they are an ordinary upstream user (e.g. any Google account, or a member of B's Auth0 tenant) and obtain an `id_token` with `aud = <B's provider_client_id>` from the upstream directly (implicit/hybrid `response_type=id_token` to a redirect registered on that client, or any SPA that uses the same client id — the documented use case of `/federation/token`).

The injected row also changes tenant-membership answers elsewhere: `internal/user/service_user.go:2300-2327` (`userHasTenantAccess`, `ValidateTenantAccess`) decide tenant membership by scanning the user's *identities'* `tenant_id`, not `users.tenant_id`, so after the link the tenant-A user is treated as belonging to tenant B by every admin guard that uses these helpers (and tenant-B admins can read/modify the tenant-A account).

The error path also echoes internal validation detail to the caller (`"external token validation failed: " + err.Error()`), including discovery URLs and SSRF-guard messages with resolved IPs.

## Impact / failure scenario
A user who can self-register in **any** tenant becomes a principal in a tenant that never provisioned them, defeating closed-directory / invite-only controls and leaving a cross-tenant `user_identities` row that admin tools for tenant B do not list as a tenant-B user. Inactive providers can also be linked.

## Root cause
`LinkIdentity` predates the tenant-scoped `StartIdentityLink` and was never given the same guard; identifiers are global and the handler passes only `userID`, not the caller's tenant.

## Recommended fix
1. Pass the authenticated tenant into `LinkIdentity` and require `idp.TenantID == tenantID` and `idp.Status == active` (return NotFound for cross-tenant, as `StartIdentityLink` does).
2. In `attachResolvedIdentity`, assert the target user's `TenantID == idp.TenantID` (defense in depth for every caller).
3. Consider removing the raw-`id_token` link endpoint now that the OAuth redirect link flow exists (it is the only path that accepts a token not bound to a nonce we issued — any replayed `id_token` for the client id works).
4. Return a generic "external token validation failed" without `err.Error()`.
5. Add a data check/migration-time assertion that `user_identities.tenant_id = users.tenant_id`, and repair any existing cross-tenant rows.

## Acceptance criteria
- [ ] Linking with a provider identifier from another tenant returns 404 and writes nothing.
- [ ] Linking with an inactive provider is refused.
- [ ] No code path can create a `user_identities` row whose `tenant_id` differs from the user's `tenant_id`.
- [ ] Error responses do not include upstream/discovery error text.

## Tests to add
- `service_federation_test.go`: `LinkIdentity` with an IdP whose `TenantID` ≠ caller tenant → NotFound, `Create` never called.
- Inactive IdP → Validation error.
- `handler_federation_test.go`: tenant taken from auth context and passed through.
- Integration: cross-tenant link attempt followed by broker login at tenant B → no code issued.

## Related
- IDP-001 (same slug-keyed lookup family).
- Area 02 (OAuth flows): `issueAuthorizationCode` / token endpoint should assert user tenant == client tenant as defense in depth.
- Area 04 (tenancy): tenant-isolation invariant tests.

## Re-audit 2026-11-28
Re-checked the Likely part. After the cross-tenant link, a broker login at tenant B resolves the tenant-A user (`internal/idp/service_federation.go:1253-1262`); `issueAuthorizationCode` stores `UserID` with `client.TenantID` and checks neither user tenant nor status (`internal/oauth/service_authorize.go:934-958`); redemption resolves `sub` with `FindByUserIDAndClientReachable` (`internal/oauth/service_token.go:1111-1119`, `internal/user/repository_user_identity.go:90-111`), which matches the linked identity row because it carries tenant B and B's IdP id. So tokens are issued for the tenant-A user. Also: `LinkIdentity` does not check `idp.Status`, returns `err.Error()` of the verifier to the caller (`service_federation.go:675`), and the handler audits with tenant 0 (`internal/idp/handler_federation.go:187`, `:214`).

## Fix 2026-11-28
**Changed.**
- `FederationService.LinkIdentity` now takes the caller's tenant. A provider of another tenant returns 404 (same rule as `StartIdentityLink`) and an inactive provider returns a validation error, both before the token is checked or anything is written.
- `POST /account/identities/link` takes the tenant from the auth context (401 without one) and audits with it instead of 0.
- `CompleteIdentityLink` passes the tenant recorded at `StartIdentityLink`.
- The token-validation error is now the generic "external token validation failed"; the detail is logged server-side.

**Not done.**
- Recommendation 2 (assert `users.tenant_id == idp.TenantID` in `attachResolvedIdentity`): tenant membership is decided through identities (`ValidateTenantAccess`), so `users.tenant_id` is not the membership test. Both callers now check the provider against the authenticated tenant instead.
- Recommendation 3 (remove the raw-`id_token` endpoint).
- Recommendation 5 (data repair): pre-release, no data.
- The unlink handler still audits with tenant 0.

**Tests** (each fails without the fix): `TestFederationService_LinkIdentity_TenantAndStatus` (another tenant gives 404, inactive is refused, no verifier detail is echoed, and no write in any case), and `TestFederationHandler_LinkIdentity` (`no tenant returns 401`, `success passes the caller's tenant`).
