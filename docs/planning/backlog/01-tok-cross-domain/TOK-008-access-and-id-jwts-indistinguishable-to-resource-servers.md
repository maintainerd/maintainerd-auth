# TOK-008: JWT access tokens carry no `typ: at+jwt` and default `aud` equals the client_id, so a resource server cannot tell an ID token from an access token

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/jwt/jwt.go:486-503, 713-728, 934-963`; `internal/oauth/service_token.go:984-991` (**in-flight file**); consumer: `maintainerd-sdk/auth/verifier.go` |
| Standard | RFC 9068 §2.1 (JWT access tokens MUST carry `typ: at+jwt`) and §4 (RS MUST check it); RFC 8725 §3.11 (explicit typing); OIDC Core §2 |

## Summary
maintainerd separates ID tokens from access tokens internally with a private `token_type` claim (`ValidateAccessTokenWithContext`). A third-party resource server cannot. Both token kinds are RS256/PS256 JWTs from the same `kid` with the same `iss` and `sub`, and when no API audience is requested (the default), both have `aud = client_id`. The JOSE header is the library default `typ: JWT`. An RS following the documented model ("verify JWT (JWKS, iss/aud/exp)", `plan/03-auth-and-security.md:66`) therefore accepts an ID token as a bearer credential. maintainerd's own Go SDK verifier does exactly that. The SDK also reads a `tenant` claim that the server never mints.

## Evidence
1. No explicit typing: `generateTokenWithAlgorithm` sets only `kid` (`jwt.go:960-963`). golang-jwt's `NewWithClaims` defaults the header to `"typ": "JWT"` (module `token.go:50`).
2. Same audience by default. `service_token.go:984-991`:
   ```go
   if client.Identifier != nil {
       audience = *client.Identifier
       identifier = *client.Identifier
   }
   if apiAudience != "" {
       audience = apiAudience
   }
   ```
   The ID token uses `aud: clientID` (`jwt.go:716`). The first-party path also uses `aud = client identifier` (`authn/token_helper.go:123-131`).
3. The only discriminator is undocumented: the `token_type` claim (`jwt.go:498, 723`), enforced only inside this server (`jwt/token_type_test.go:19-64`, readable test file). No resource-server validation guide exists in `docs/` (only `features/federation.md` mentions resource servers).
4. SDK: `maintainerd-sdk/auth/verifier.go:48-58` checks only alg, iss and aud, so it accepts ID tokens. `:68` reads `mc["tenant"]`, while the server mints `tenant_id` (`jwt.go:533-535`).
5. Note: `validateTokenClaims` requires `aud` to be a string (`jwt.go:1168`). Every minting path emits a string (`jwt.go:489, 716, 887, 1007, 1249`) and every consumer reads a string, so this is consistent today. It must change only if multi-resource audiences are introduced.

## Impact / failure scenario
ID tokens live longer (1h vs 15m) and are more exposed. They travel in the front channel, sit in `__Host-id_token` cookies (`cookie.go:214-216`), and are sent as `id_token_hint` query parameters that end up in logs. Anyone who obtains one can call any RS that validates `iss`/`aud`/`exp` via JWKS and be treated as the user, even after the access token has expired.

## Root cause
Token-type separation was implemented as a private claim instead of the standard JOSE `typ`, and access tokens default to the client as audience.

## Recommended fix
1. Set the header `typ: at+jwt` on access tokens (RFC 9068) and `typ: logout+jwt` on logout tokens. Keep `token_type` for backward compatibility.
2. Make `ValidateAccessTokenWithContext` also require `typ == at+jwt`, after a deprecation window of one access-token TTL.
3. Encourage audience-bound tokens. Document that resource servers MUST require `aud` = their API identifier, obtained via `audience`/`resource` on `/authorize` (RFC 8707). Consider a per-tenant default API audience so access tokens are never `aud=client_id`.
4. Publish a "Validating maintainerd tokens" section in `docs/features/oauth2-oidc.md`: exact `iss`, `aud` = API identifier, `typ`, allowed `alg` per JWKS, `tenant_id`, `permissions`, and `cnf.jkt` (DPoP required).
5. Fix the Go SDK (check `typ`, read `tenant_id`).

## Acceptance criteria
- [ ] Access tokens carry `typ: at+jwt`. ID tokens do not.
- [ ] maintainerd rejects a token without `at+jwt` as an access token (after the window).
- [ ] The docs contain the RS validation contract.
- [ ] The SDK verifier rejects ID tokens and exposes `tenant_id`.

## Tests to add
- `jwt` tests: header `typ` for each token kind; the access validator rejects an ID token by `typ` alone, even with `token_type` forged out (signature-valid test fixture).
- SDK test: an ID token is rejected.

## Related
TOK-011 (alg advertising). See 08-ecosystem-sdk (verifier), 02-oauth (RFC 8707 audience defaults).

## Fix 2026-11-28
Access tokens now carry the JOSE header `typ: at+jwt` (`GenerateAccessTokenWithOptionsContext` → `generateTokenWithAlgorithm(..., "at+jwt")`); ID, refresh, logout and challenge tokens keep `typ: JWT`. Checked first that no in-repo verifier rejects it: server `ValidateToken*`, JWT/multi-issuer middleware and the gRPC interceptor do not read the header `typ` (only DPoP proofs do); the Go SDK (`auth/verifier.go`) and JS SDK (`src/verify.ts`) check `typ` only on DPoP proofs. Test: `jwt` `TestAccessTokenHeaderTypIsAtJWT` (failed before). Left open: enforcing `typ` in `ValidateAccessTokenWithContext` after a deprecation window, `logout+jwt`, the default `aud`, the RS validation guide, SDK `typ` checks. External RSs with strict typ verifiers (e.g. Nimbus/Spring defaults that accept only `JWT`) may need to allow `at+jwt`.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e06ef530`).** Logout tokens carry the JOSE header `typ: logout+jwt` (`GenerateLogoutToken`). The receiver does not read the header, so nothing else changes.
**Test** (fails without the fix): `TestAccessTokenHeaderTypIsAtJWT` (logout token case).
**Left open.** Enforcing `typ == at+jwt` in `ValidateAccessTokenWithContext` after a deprecation window, a default API audience, the RS validation guide, SDK `typ` checks.

## Fix 2026-11-28 (sweep)
- Not changed: enforcing `typ` (TOK-008) and per-client ID-token alg (TOK-011) are in `internal/platform/jwt`, the `X-Forwarded-Prefix` htu (TOK-012) in `internal/platform/middleware`, both another fixer's area this sweep; the per-IdP back-channel receiver (TOK-015) is a new endpoint with upstream JWKS validation.

## Fix 2026-11-28 (sweep 4)
- `jwt.ValidateAccessTokenWithContext` (every request-authentication path, the gRPC interceptor and token exchange) now also requires the JOSE header `typ` to be `at+jwt` (or `application/at+jwt`, case-insensitive, RFC 9068 §4). Pre-release, so no deprecation window was needed; every minter path already sets it. The middleware test helper that hand-signs access tokens sets the header too.
- Checked: oauth, idp, federation, server, authn, user, mfa, iam, client, tenant, middleware and jwt tests pass.
- Decision on the default `aud`: kept as the client when no API is requested (Keycloak/Cognito behaviour); with `typ` enforced a resource server can tell an access token from an ID token.
- Left open: `typ` checks in the external SDKs (other repos) and an RS validation guide.
- Test: `TestValidateAccessTokenWithContext_EnforcesTokenType/an_access-token_claim_set_under_typ_JWT_is_rejected_(TOK-008)` (fails on the old code).
