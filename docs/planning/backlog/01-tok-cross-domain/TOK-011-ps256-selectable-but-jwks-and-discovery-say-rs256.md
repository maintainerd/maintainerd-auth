# TOK-011: Tenants can select PS256, but JWKS labels every key RS256 and discovery lists only RS256

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: set the tenant `security_settings.token.signing_algorithm = "PS256"` and log in through an openid-client or jose-based RP. Expect an "unexpected JWT alg received, expected RS256" or "alg mismatch" error. |
| Mode | Both |
| Component | `internal/secpolicy/validation_setting.go:347-348`; `internal/oauth/service_security_policy.go:93-94`; `internal/authn/token_helper.go:102, 147, 172`; `internal/oauth/handler_discovery.go:57, 168-175`; `internal/oauth/startup_signing_key.go` (rows stored `Algorithm: "RS256"`); consumer `maintainerd-sdk/auth/verifier.go:49` |
| Standard | RFC 7517 §4.4 (`alg` on a JWK restricts its use); OIDC Discovery §3 (`id_token_signing_alg_values_supported`); OIDC Core §3.1.3.7 step 7 / OIDC Registration (`id_token_signed_response_alg` defaults to RS256) |

## Summary
Per-tenant policy accepts `signing_algorithm ∈ {RS256, PS256}` and applies it to access, ID and refresh tokens. Everything an RP reads says the opposite. Every JWK is published with `"alg": "RS256"`, discovery advertises `id_token_signing_alg_values_supported: ["RS256"]`, and clients have no per-client `id_token_signed_response_alg`. Strict libraries reject the PS256 tokens, including maintainerd's own Go SDK (`WithValidMethods("RS256","ES256")`). Flipping one tenant setting silently breaks every integration in that tenant.

## Evidence
1. The setting is accepted (`validation_setting.go:347`): `!oneOf(*d.SigningAlgorithm, "RS256", "PS256")`.
2. The setting is applied to tokens: `oauth/service_security_policy.go:93-94` (`opts.SigningAlgorithm = tokenPolicy.SigningAlgorithm`) and `authn/token_helper.go:102, 147, 172`.
3. JWKS hardcodes RS256 for in-memory keys (`handler_discovery.go:168-175`):
   ```go
   keys = append(keys, JWKKeyDTO{
       Kty: "RSA", Use: "sig", Kid: e.KID, Alg: "RS256", ...
   ```
   DB rows are created with `Algorithm: "RS256"` (`startup_signing_key.go:81, 191`).
4. Discovery lists RS256 only: `IDTokenSignAlgValues: []string{"RS256"}` (`handler_discovery.go:57`).
5. SDK: `maintainerd-sdk/auth/verifier.go:49`: `jwt.WithValidMethods([]string{"RS256", "ES256"})`.

## Impact / failure scenario
A tenant admin picks PS256 for compliance. From the next login, every RP using openid-client, `jose` with JWK `alg` enforcement, nimbus or Spring, plus every service using the maintainerd Go SDK, rejects all tokens for that tenant. There is no server-side error.

## Root cause
The algorithm choice was added to tenant policy without updating what is published (JWKS `alg`, discovery) or the per-client negotiation that OIDC requires.

## Recommended fix
- **Option A (recommended, small):** remove PS256 from tenant policy until per-client negotiation exists. RS256 is the OIDC baseline and universally supported. Migrate any existing PS256 setting back to RS256.
- **Option B (full):**
  - Add per-client `id_token_signed_response_alg` (OIDC Registration), defaulting to RS256.
  - Publish keys without a hardcoded `alg`, or publish distinct JWKs per alg with separate `kid`s. RFC 7517 discourages using one key with multiple algorithms.
  - Add PS256 to `id_token_signing_alg_values_supported`.
  - Choose the alg per client, not per tenant.
  - Update the SDK.

## Acceptance criteria
- [ ] No configuration can produce tokens whose `alg` contradicts JWKS or discovery.
- [ ] If PS256 is supported: discovery lists it, JWKS entries permit it, and only clients that registered for it receive PS256 ID tokens.

## Tests to add
- Validation test: PS256 rejected (Option A), or accepted only per client (Option B).
- Discovery/JWKS test: published `alg` values match the algorithms any token can carry.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [OAU-022](../02-oauth-oidc-flows/OAU-022-ps256-tenant-policy-contradicts-discovery-and-jwks.md)
TOK-008. See 08-ecosystem-sdk (verifier `alg` list), 04-tenancy (security settings).

## Re-audit 2026-11-28
Confirmed. The JS SDK verifier is stricter still: it throws on any `alg` other than `RS256` (`../maintainerd-sdk-javascript/src/verify.ts:40`) and imports keys only as RSASSA-PKCS1-v1_5 (`:74`), so a PS256 tenant fails there regardless of JWKS. The fix should keep the PS256 option and update both SDKs with it (cross-ref ECO).

## Fix 2026-11-28
SDK side only (the lead scoped this fixer to the SDKs):
- Go `auth/verifier.go`: accepts RS256, PS256 and ES256. `auth/jwks.go` ignores the JWK `alg` label, because auth publishes `RS256` for keys it also signs PS256 with. keyfunc refused that ("JWK alg does not match token alg").
- JS `src/verify.ts`: accepts RS256 and PS256; imports the key per alg (RSA-PSS saltLength 32) with the `alg` member stripped.
- Tests: Go `TestVerify/PS256_token,_JWK_labelled_RS256`; JS `accepts PS256 signed with a key auth publishes as RS256 (TOK-011)`. Both failed before the fix.
- Left open: the server JWKS `alg`, discovery `id_token_signing_alg_values_supported`, and per-client negotiation.

## Fix 2026-11-28 (server JWKS and discovery)
Server side: JWKS entries carry no `alg` (RFC 7517 §4.4 makes it optional): one RSA key signs RS256 or PS256 per the tenant's token policy, so any single label is wrong for one of them (`pemToJWK`, JWKS handler, `JWKKeyDTO.Alg` is `omitempty`). Discovery `id_token_signing_alg_values_supported` is `["RS256","PS256"]`. Both SDKs already ignore/strip the JWK `alg` (previous fix), so they are unaffected. Test: `TestOAuthDiscoveryHandler_JWKSPublishesActiveRows` asserts no `alg` (failed with `alg: RS256`). Left open: per-client algorithm negotiation (`id_token_signed_response_alg`).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Not changed this round (branch `worktree-agent-a0cc963cf0d85887d`).** Per-client `id_token_signed_response_alg` negotiation is a mint-time change; it belongs with ARC-022's consolidated mint.

## Fix 2026-11-28 (sweep 4)
- Not changed: per-client ID-token algorithm negotiation needs a client column and a mint-time change (ARC area this sweep).

## Fix 2026-12-03
- New client column `id_token_signed_response_alg` (`RS256`/`PS256`, CHECK `chk_clients_id_token_alg`, NULL = inherit). It overrides the tenant `signing_algorithm` for that client's ID tokens only (`buildIDTokenParamsWithPolicy`, shared by code, refresh, device and CIBA). Unset inherits the tenant policy, as Keycloak's per-client "ID token signature algorithm" does.
- Set through the client `config` (`applyConfigToClientColumns`, reported back by `effectiveClientConfig`), the console form ("ID Token Signature Algorithm" under Step-up & Session Security; TS not compiled), and Dynamic Client Registration (`id_token_signed_response_alg` in the request, stored, echoed in the register and read responses; anything other than RS256/PS256 → `invalid_client_metadata`). OpenAPI updated.
- Discovery already lists `["RS256","PS256"]` and JWKS entries carry no `alg` (earlier fixes), so every token's alg matches what is published.
- Preserved: clients without the setting behave as before; access and refresh tokens keep the tenant policy.
- DB: `ALTER TABLE clients ADD COLUMN id_token_signed_response_alg VARCHAR(10), ADD CONSTRAINT chk_clients_id_token_alg CHECK (id_token_signed_response_alg IS NULL OR id_token_signed_response_alg IN ('RS256','PS256'));`
- Tests: `TestBuildIDTokenParams/the_client's_id_token_signed_response_alg_wins_over_the_tenant_policy_(TOK-011)`, `TestOAuthRegisterService_Register/id_token_signed_response_alg_is_stored_and_echoed;_an_unsupported_alg_is_refused_(TOK-011)`, `TestApplyConfigToClientColumns_IDTokenSigningAlg` (fail without the change: field did not exist / RS256 returned).
