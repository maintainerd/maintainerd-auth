# IDP-028: SAML SP-initiated logout accepts an `id_token_hint` issued to any client (and any tenant) and then revokes *all* of the subject's sessions

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (re-audit 2026-11-28: cross-tenant variant traced in code) |
| Mode | Both |
| Component | `internal/idp/service_saml_slo.go` (`InitiateSAMLLogout`, `resolveSAMLLogoutSubject`) |
| Standard | OpenID Connect RP-Initiated Logout 1.0 §2 (OP verifies the hint was issued to the requesting RP when `client_id` is supplied); SAML 2.0 Profiles §4.4 |

## Summary
`GET|POST /federation/saml/logout` is unauthenticated; its only credential is `id_token_hint`. The hint is checked for signature, expiry and `token_type=id`, then the `sub` is looked up within the SAML IdP's tenant. Nothing checks that the hint's `aud` is the `client_id` in the request, that the hint was issued for that tenant, or that it came from a SAML login. Any party holding a user's maintainerd ID token — e.g. any third-party relying party the user signed into — can therefore trigger revocation of every session the user holds (SLO is global by design here), and because SAML-minted `sub`s are raw NameIDs (IDP-014), an ID token from another tenant whose `sub` equals the same NameID string (e.g. an email) resolves to a different person.

## Evidence
`internal/idp/service_saml_slo.go:112-131`
```go
claims, err := idpValidateIDTokenHint(ctx, idTokenHint)
...
if tokenType, _ := claims["token_type"].(string); tokenType != jwtlib.TokenTypeID { ... }
sub, _ := claims["sub"].(string)
...
identity, err := s.userIdentityRepo.FindByTenantProviderAndSub(idp.TenantID, idp.Provider, sub)
```
`internal/idp/service_saml_slo.go:74` — `revokeSAMLLogoutSessions(ctx, user.UserID, …)` → `RevokeAllSessions` (`:184`) before any IdP interaction. `in.ClientID` is only used for the optional post-logout redirect (`:147-172`).

## Impact / failure scenario
Forced global sign-out (denial of service) of a user by any RP that holds their ID token, or across tenants when SAML NameIDs collide. No privilege gain.

## Root cause
The hint is treated as proof of the *user's* intent without binding it to the requesting client/tenant.

## Recommended fix
Require `client_id`, verify `aud` contains it and that the client belongs to `idp.TenantID` and is connected to this IdP; verify the hint's session (`sid`) belongs to the user and revoke that session (plus SAML SLO) rather than every session, or require user confirmation (OIDC RP-Initiated Logout recommends prompting when the hint cannot be trusted).

## Acceptance criteria
- [ ] A hint whose `aud` does not match the supplied `client_id` (or whose tenant differs from the IdP's) is rejected without revoking anything.
- [ ] Only the session referenced by the hint (and its SAML session) is terminated unless global logout is explicitly requested by an authenticated user.

## Tests to add
- `service_saml_slo_test.go`: hint with foreign `aud` → Unauthorized, `RevokeAllSessions` not called; hint from another tenant → rejected.

## Related
- IDP-001 (slug-keyed lookup, incl. IdP-initiated LogoutRequest), IDP-014 (NameID used as `sub`).
- Area 03 (sessions) — logout semantics.

## Re-audit 2026-11-28
`idpValidateIDTokenHint` is `jwtlib.ValidateTokenWithContext` (`internal/idp/service_saml_slo.go:23`), which picks the key by `kid` from one process-wide key store with no tenant input (`internal/platform/jwt/jwt.go:1067-1113`). A tenant-A ID token therefore verifies at tenant B's `/federation/saml/logout`; the only remaining gate is the `sub` lookup in B (`service_saml_slo.go:125`), so the cross-tenant variant needs only a NameID-string collision (e.g. email NameIDs, see IDP-014).

## Fix 2026-11-28
- `InitiateSAMLLogout` now requires `client_id`. `resolveSAMLLogoutSubject` (`internal/idp/service_saml_slo.go`) resolves that client through its connection to this provider and requires `client.TenantID == idp.TenantID`, and refuses a hint whose `aud` does not contain the client's identifier. Client identifiers are global, so the `aud` check also pins the hint to the provider's tenant, which the shared signing key cannot. A refused hint revokes nothing.
- Subject resolution follows IDP-014: tokens now carry the user's built-in `sub`, not the NameID, so the hint's `sub` is resolved with `FindByTenantAndSub(idp.TenantID, sub)` and then the identity THIS provider issued (`FindByUserIDAndIdentityProviderID`), whose NameID goes into the LogoutRequest. Without this, IDP-014 would have broken SP-initiated SLO.
- Left open: revoking only the hint's session. SLO stays global (SAML Core §3.7, documented in the code), and federation ID tokens carry no `sid` yet. Since only the client the user signed into can now trigger it, the remaining risk is low. This needs a product decision.
- Tests (`service_saml_slo_test.go`, `TestInitiateSAMLLogout`): `a hint issued to another client revokes nothing`, `a client of another tenant revokes nothing`, `client_id is required`. All three fail with the checks reverted. Existing SLO tests updated to the client-bound hint.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Not changed this round (branch `worktree-agent-a0cc963cf0d85887d`).** Session-scoped SAML SLO still needs a product decision and a `sid` on federation ID tokens.

## Fix 2026-11-28 (sweep 4)
- Product decision (Keycloak parity): an SP-initiated SAML logout ends the session the hint names. Federation ID tokens now carry `sid` (`generateTokens` passes the session id to the ID token), and `InitiateSAMLLogout` revokes only that session (`SessionService.RevokeSession`, which also revokes its refresh tokens). A hint without `sid` keeps the global logout; an IdP-initiated `LogoutRequest` stays global (it names no local session).
- Test: `TestInitiateSAMLLogout/a_hint_with_sid_ends_only_that_session` (fails on the old code). The idp session mock now records single-session revokes.
