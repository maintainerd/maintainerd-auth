# IDP-012: Direct federation credentials are stamped `amr=["mfa"]` for single-factor upstream logins, and no federated path applies the tenant's MFA policy

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`generateTokens`, `ResolveBrokerUser`), `internal/idp/service_saml.go` |
| Standard | RFC 8176 (AMR values), OIDC Core §2 (`amr`/`acr` semantics); NIST SP 800-63C §5.3 (assertion of authentication strength) |

## Summary
`generateTokens` — used by `/federation/token`, `/federation/oauth2/callback` and the SAML exchange — hard-codes `amr: ["mfa"]` in both the access token and the ID token, even though nothing about the upstream login (e.g. a Google password sign-in, a SAML assertion with `AuthnContextClassRef=Password`) was checked, and `acr` is simultaneously `"1"` (single factor). Relying parties that gate sensitive operations on `amr` containing `mfa` are told a password-only login was multi-factor. Separately, none of the federated paths (including the browser broker, which records `amr=["federated"]`) evaluates the tenant's MFA `mode` (`enforced`/`optional`), so a tenant that enforces MFA for every user has it bypassed by any linked social/enterprise identity, including for users who enrolled a local factor.

## Evidence
`internal/idp/service_federation.go:1857-1861, 1886-1890`
```go
accessOpts := &jwtlib.AccessTokenOptions{
	AMR:       []string{jwtlib.AMRMFA},
	ACR:       jwtlib.ACRLevel1,
	SessionID: sessionID,
}
...
idToken, err := idpGenerateIDTokenWithContext(ctx, sub, …, &jwtlib.IDTokenParams{
	RequestedScopes: strings.Fields(shared.DefaultTokenScope),
	AMR:             []string{jwtlib.AMRMFA},
	ACR:             jwtlib.ACRLevel1,
```
`internal/platform/jwt/jwt.go:1051` — `AMRMFA = "mfa"`; `:1057` — `ACRLevel1` is "single-factor authentication (password only)".
Broker path: `service_federation.go:1314-1318` (`AMR: []string{"federated"}, ACR: "1"`) — honest, but no MFA policy evaluation.
Tenant MFA enforcement exists only for first-party login: `internal/authn/service_login.go:712, 767, 861` (`policy.Mode == "enforced"`); nothing in `internal/idp` loads or evaluates the MFA policy.

## Impact / failure scenario
- Downstream apps (and token exchange, which propagates `amr` from the subject token) treat a single-factor federated login as MFA → step-up/MFA gates at RPs bypassed with only the upstream password.
- Tenants that set MFA `mode=enforced` have no enforcement for federated users; a compromised upstream password (or any linked upstream identity, see IDP-003) skips the second factor the user enrolled locally.

## Root cause
`generateTokens` was copied from a path where MFA had been completed, and federation was treated as outside the MFA policy without an explicit decision or setting.

## Recommended fix
1. Never emit `mfa` unless MFA was actually verified. For federated logins derive `amr` from upstream evidence: OIDC `amr`/`acr` claims (e.g. Entra/Okta `amr`), SAML `AuthnContextClassRef`; otherwise emit a documented non-MFA value and `acr=1`.
2. Add a per-provider setting "trust upstream MFA assertion" and a tenant rule for federated logins: when `mode=enforced` (or the user has an enrolled local factor), require a trusted upstream MFA assertion or a local MFA challenge before issuing the session/code (Keycloak post-broker-login flow; Auth0 MFA for all connections).
3. Route the direct-token flows through the same decision so all federated paths agree.

## Acceptance criteria
- [ ] No federated credential contains `amr: mfa` unless an MFA step was verified (locally or via a trusted upstream claim).
- [ ] With tenant MFA `mode=enforced`, a federated login without upstream MFA evidence triggers a local MFA challenge (or is refused).
- [ ] `acr`/`amr` are consistent with each other.

## Tests to add
- `service_federation_test.go`: capture `generateTokens` options → `AMR` does not contain `mfa` for a plain OIDC login; contains it when the upstream token carries `amr: ["mfa"]` and the provider trusts upstream MFA.
- Broker test: enforced MFA policy + no upstream MFA → challenge required.

## Related
- Area 03 (authn/MFA/sessions) — MFA policy engine and step-up.
- Area 02 — token exchange `amr` propagation.

## Re-audit 2026-11-28
Same root cause, extra effect: the idp package has its own `generateTokens` (`internal/idp/service_federation.go:1823-1920`) instead of the OAuth token builder. Besides `amr:["mfa"]` (`:1858`, `:1888`) it mints access tokens with `aud` = client identifier only and no `permissions` claim (`:1864-1873`), while the OAuth path adds the API audience and permissions (`internal/oauth/service_token.go:986-991`, `:1009-1024`) and derives AMR/ACR from the session (`:996-1005`). Tokens from `/federation/token`, `/federation/oauth2/callback` and `/federation/saml/exchange` are therefore rejected by any resource server that requires its API identifier as `aud` or checks permissions — one contributor to "login works, token rejected" for external apps. Fix by reusing the OAuth token builder; keep the `LoginResponseDTO` shape. Cross-ref OAU-006 (broker session acr "1" / MFA policy skipped, `service_federation.go:1314-1316`), owned by area 02.

## Fix 2026-11-28
- `generateTokens` (`internal/idp/service_federation.go`), used by `/federation/token`, `/federation/oauth2/callback` and SAML, now follows the OAuth token endpoint's rules. The access token's `aud` is the API named by an optional `audience` / `resource` body field once it is verified as an active API linked to the client; otherwise it is the client identifier. With an API audience it stamps the same `permissions` claim. Both rules are the OAuth package's own code (`oauth.ResolveClientAudience`, `oauth.PermissionNamesForAudience`, exported for this), reached through a new `idp.TokenAudienceResolver` consumer interface wired in `internal/app` (`idpTokenAudienceResolver`). An audience that cannot be verified mints nothing (400).
- `amr` is now `["federated"]`, matching the session row the same login writes. It is never `mfa`. `acr` stays `1`.
- MFA policy was already handled by OAU-006: `refuseWhenMFAEnforced` refuses every federated path when the tenant enforces MFA (the "or is refused" branch of the acceptance criteria). A per-provider "trust upstream MFA" setting was not added.
- Preserved: the `LoginResponseDTO` shape, ID token `aud` = client, and requests without an audience behave as before. SAML initiate takes no audience, so SAML tokens keep `aud` = client.
- Tests: `TestFederationService_GenerateTokens_AudienceAndPermissions` (5 sub-tests). With the fix reverted, the aud/permissions/amr sub-tests fail.
