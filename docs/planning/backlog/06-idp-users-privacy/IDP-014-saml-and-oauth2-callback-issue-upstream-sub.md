# IDP-014: SAML and `/federation/oauth2/callback` logins issue maintainerd credentials whose `sub` is the raw upstream subject (e.g. a NameID email), so one user has different `sub`s per login method

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_saml.go` (`HandleSAMLResponse`), `internal/idp/service_federation.go` (`ExchangeOAuth2Code`, `ExchangeExternalToken`) |
| Standard | OIDC Core 1.0 §2 (`sub`: locally unique, never reassigned, stable for the End-User at this issuer) and §5.7 (RPs key users on `iss`+`sub`); GDPR Art. 5(1)(c) data minimisation |

## Summary
`/federation/token` mints credentials with the user's stable built-in maintainerd `sub`, but the SAML ACS and `/federation/oauth2/callback` mint them with the `sub` of the *external* identity row — the upstream NameID / provider user id. The same person therefore appears to relying parties as different subjects depending on how they signed in, and SAML deployments using the common `emailAddress` NameID format put the user's email address into `sub` of every access/ID token. If the IdP uses transient or rotating NameIDs, the subject changes on every login.

## Evidence
SAML — external identity's `sub` becomes the credential subject:
`internal/idp/service_saml.go:224-228, 243`
```go
identity, txErr := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(user.UserID, idp.IdentityProviderID)
...
internalSub = identity.Sub          // = assertion.Subject.NameID.Value (line 157)
...
loginResp, err := s.generateTokens(ctx, internalSub, user, client)
```
OAuth2 callback — same: `internal/idp/service_federation.go:633-637, 650`.
Token exchange — built-in identity instead: `internal/idp/service_federation.go:439-450` (`internalSub = defaultIdentity.Sub`).
`generateTokens` passes that value as `sub` to the access, ID and refresh credentials (`:1866-1899`).

## Impact / failure scenario
- RPs that (correctly) key accounts on `iss`+`sub` create duplicate accounts for a user who signs in once by password/OIDC and once by SAML; authorization data splits.
- Email addresses (or employee ids) leak into `sub`, a claim many RPs log and propagate; GDPR erasure of the user cannot reach it.
- Changing a user's NameID at the IdP silently becomes a "new user" downstream.

## Root cause
Each federation entry point independently chooses which identity row's `sub` to mint with; only `ExchangeExternalToken` (and the Mode B resolver) use the built-in identity designed as "a stable sub for the user" (`provisionUser` comment, `service_federation.go:1628-1631`).

## Recommended fix
1. Make every first-party credential minted by federation use the user's built-in system identity `sub` (as `ExchangeExternalToken` already does). Keep upstream subjects internal (identity rows, audit), never in maintainerd tokens.
2. Default the SAML AuthnRequest NameIDPolicy to `persistent` (already the default) and warn in the console when `emailAddress`/`transient` is configured.
3. If pairwise subjects are wanted, implement OIDC pairwise `sub` explicitly rather than leaking upstream values.

## Acceptance criteria
- [ ] A user receives the same `sub` from password login, broker login, `/federation/token`, `/federation/oauth2/callback` and SAML for the same client.
- [ ] No maintainerd credential contains an upstream NameID or provider user id as `sub`.

## Tests to add
- `service_saml_test.go`: assert `generateTokens` receives the built-in identity `sub`, not the NameID.
- `service_federation_test.go`: same for `ExchangeOAuth2Code`.

## Related
- IDP-001 (identity keying), IDP-017 (SAML bypasses the authorize pipeline).

## Re-audit 2026-11-28
Recommendation checked against the token consumers. Every protected request and the refresh grant resolve the user with `FindBySubAndClientID` (`internal/platform/middleware/user_middleware.go:106`, `internal/user/repository_user.go:211-240`, `internal/authn/service_refresh.go:84-90`), which only matches when the identity owning `sub` belongs to an IdP ENABLED on the client. Minting the built-in `sub` is safe for normal clients because the built-in connection can be neither removed nor disabled (`internal/client/client_matrix.go:186-215`). It is NOT safe for clients that have no built-in connection (e.g. DCR clients, OAU-028): there `/federation/token` already mints an unreachable `sub` and every API call/refresh fails. So implement step 1 by reusing the OAuth path's resolver `resolveUserSub` → `FindByUserIDAndClientReachable` (built-in first, `internal/user/repository_user_identity.go:90-111`) rather than hard-coding the system identity. That keeps today's `/federation/token` result for normal clients and fixes SAML/oauth2-callback.

## Fix 2026-11-28
- `generateTokens` now resolves `sub` itself with `FindByUserIDAndClientReachable` (new on `idp.UserIdentityRepository`). This is the lookup the OAuth grants' `resolveUserSub` uses: the built-in identity first, else the first identity whose provider is enabled on the client. The three entry points no longer pick an identity row. The query is shared with the OAuth adapter (`clientReachableIdentityQuery` in `internal/app/adapters_oauth.go`), so the two cannot drift.
- Effect: SAML and `/federation/oauth2/callback` now mint the built-in `sub`, not the NameID or upstream id. `/federation/token` is unchanged for normal clients and no longer mints an unreachable `sub` for clients without a built-in connection. A user with no identity reachable at the client gets 401 instead of a token no API accepts.
- Not done: a console warning for `emailAddress`/`transient` NameID formats. The NameID no longer reaches tokens, so this is cosmetic.
- Tests: `TestFederationService_ExchangeOAuth2Code_MintsClientReachableSub` fails on the unfixed code (it mints `external-id` instead of `builtin-sub`). `ExchangeExternalToken_Branches/no identity reachable at the client mints nothing` replaces the old "default identity missing" case.
