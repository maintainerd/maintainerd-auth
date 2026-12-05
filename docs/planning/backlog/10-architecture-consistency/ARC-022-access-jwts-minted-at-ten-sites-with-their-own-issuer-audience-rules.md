# ARC-022: Access tokens are minted at ten call sites in six packages, and each site picks its own issuer, audience and realm

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Consistency · Security-relevant design · Tech debt |
| Severity | High |
| Confidence | Confirmed (all ten call sites read; the per-flow `aud` values below are traced in code). The effect on a given external resource server is Likely: it depends on what that server checks in `aud`. |
| Mode | Both |
| Component | `internal/authn/token_helper.go`, `internal/user/service_account.go`, `internal/idp/service_federation.go`, `internal/mfa/service_mfa.go`, `internal/federation/service_workload_exchange.go`, `internal/oauth/{service_token,service_ciba,service_device,service_token_exchange}.go`, `internal/platform/jwt` |
| Standard | RFC 9068 §2.2–§3 (`aud` = the resource the token is for); RFC 8707 (resource indicators); OIDC Core §2 |
| Found | Re-audit 2026-11-28 |

## Summary
There is no single place that issues an access token. Ten call sites in six packages each call `jwt.GenerateAccessTokenWithOptionsContext` directly. Each one decides for itself what goes into `iss`, `aud`, `client_id` and the realm (`provider_id`). Four separate "realm" helpers exist. The copies have already drifted. The code's own comments record two past bugs caused by this: the realm drift that made refresh work only once, and an ID token whose `iss` disagreed with its access token. Today the same user and client still get a different `aud` depending on which flow issued the token. That is one concrete way a token from maintainerd can be accepted by one resource server and rejected by another.

## Evidence
`aud` / `iss` chosen at each site (argument 5 / 4 of `GenerateAccessTokenWithOptionsContext`):

| # | Site | `aud` | `iss` | realm helper |
|---|---|---|---|---|
| 1 | `internal/authn/token_helper.go:123-131` (password, magic link, SMS login, register) | `*client.Identifier` | `jwt.TokenIssuerPtr(client.Domain)` | `authnTokenRealm` (`:63`) |
| 2 | `internal/user/service_account.go:1079-1087` (account flows) | `*client.Identifier` | `jwt.TokenIssuerPtr(client.Domain)` | `accountTokenRealm` (`:1133`) |
| 3 | `internal/idp/service_federation.go:1866-1874` (social / federated login) | `*client.Identifier` | `jwtlib.TokenIssuerPtr(client.Domain)` | `federationTokenRealm` (`:1922`) |
| 4 | `internal/oauth/service_token.go:975-1024` (`generateTokens`: code + refresh) | client identifier, or the requested API audience | `jwt.TokenIssuerPtr(client.Domain)` | `tokenRealm` (`:1150`) |
| 5 | `internal/oauth/service_token.go:640` (client_credentials) | API audience | `issuer` | `tokenRealm` |
| 6 | `internal/oauth/service_ciba.go:363-371` | **issuer** | `issuer` | `providerID` local |
| 7 | `internal/oauth/service_device.go:357-365` | **issuer** | `issuer` | `providerID` local |
| 8 | `internal/oauth/service_token_exchange.go:229` | `audience` | `issuer` | `providerID` local |
| 9 | `internal/federation/service_workload_exchange.go:254-262` | `audience` | `strings.TrimRight(config.AppPublicHostname, "/")` | `wif:<uuid>` |
| 10 | `internal/mfa/service_mfa.go:1565` (step-up) | own rule | own rule | own rule |

Each site also has its own package-level test seam for the same function: `oauthTokenGenerateAccessTokenWithOptionsContext` (`oauth/service_token.go:37`), `oauthTokenExchangeGenerate…` (`oauth/service_token_exchange.go:31`), `idpGenerate…` (`idp/service_federation.go:128`), `wifGenerateAccessToken` (`federation/service_workload_exchange.go:45`), `accountGenerate…` (`user/service_account.go:66-69`), `generateStepUpAccessToken` (`mfa/service_mfa.go:58`).

Drift already recorded in the code:
- `internal/authn/token_helper.go:67-74`: the realm helper "previously preferred client.IdentityProvider … that drift made the SECOND refresh fail".
- `internal/authn/token_helper.go:152-158`: the ID token "passed the raw client domain while the access token had already moved to jwt.TokenIssuer … every compliant RP rejected the ID token".
- `internal/authn/token_helper.go:107-113`: tenant_id stamping "Mirrors the OAuth token path", a hand copy.

Claim policy also differs: the OAuth path takes TTL/DPoP from `s.clientAccessTokenOpts(client)` (`oauth/service_token.go:993`); the authn path takes them from a `tokenAuthContext` built from security policy; device/CIBA use `deviceAccessTokenOpts`/`cibaAccessTokenOpts` (`oauth/service_device.go:438`, `service_ciba.go:399`).

## Impact / failure scenario
- An app on an external host registers an API audience and validates `aud` on its resource server. A user who signs in through the hosted login page (`/login`, site 1) gets `aud = client_id`. The same user through the code grant with `resource`/`audience` gets `aud = API identifier`. Through device code or CIBA they get `aud = issuer` (OAU-009). The resource server accepts one and rejects the others, and nothing in maintainerd explains why. This is one of the causes of "login works but the token is rejected".
- Any change to the claim rules (issuer normalisation, tenant_id stamping, signing algorithm, `sid`) has to be repeated in up to ten places. The comments above show that it has been missed before.

## Root cause
Token minting is treated as a helper that every flow calls, not as one service with one policy. The layering rule "one owner per rule" (ARC-005) was never applied to token issuance.

## Recommended fix
1. Add one issuer component (for example `oauth.TokenMinter`, or a small `internal/tokens` package used through a consumer interface in each domain's `deps.go`). Input: subject, client, requested resource/audience, auth context (AMR, ACR, sid, TTLs, DPoP thumbprint, extra claims). It applies one rule for `iss` (`jwt.TokenIssuer`), one rule for `aud`, one realm function and one tenant_id rule.
2. Replace the ten direct calls with calls to it, one flow at a time, each with a test that pins the current claims first.
3. Delete the four realm helpers and the per-package test seams; tests stub the one minter.

What is preserved: each flow keeps its current inputs (scope, TTL, AMR/ACR, sid, DPoP binding, refresh-token family). Signing keys, the JWT format and the issuer value stay as they are. Only the `aud` rule must be decided once by the owner. **Open question:** should `/login`, device and CIBA tokens carry the client_id, or the requested API audience like the code grant? Until that is decided, step 2 should keep each flow's current `aud` and only move the code.

## Acceptance criteria
- `grep -rn "GenerateAccessTokenWithOptionsContext" internal --include=*.go` outside `internal/platform/jwt` and the minter returns nothing.
- One realm function exists repo-wide.
- A table test runs every grant/flow for the same user and client and asserts the same `iss`, the same realm and the documented `aud` rule.

## Tests to add
- Minter unit tests: issuer normalisation (trailing slash), `aud` selection (client vs resource), tenant_id is the tenant UUID, signing algorithm honoured.
- Per-flow golden-claims tests written before the move (password login, federated login, code, refresh, client_credentials, device, CIBA, token exchange, WIF, step-up).

## Related
OAU-009 (device/CIBA `aud = issuer`), OAU-011 (refresh drops audience), TOK-019 (issuer string inconsistent; WIF trims, others do not), IAM-011 (M2M permissions not audience-bound), ARC-005 (same rule copied), ARC-013 (minting inside god functions).

## Fix 2026-11-28 (uncommitted) — owner chose "API audience, else client_id"
- Device and CIBA tokens now use `aud = client identifier` instead of the issuer (`service_device.go`, `service_ciba.go`); success tests assert it.
- Refresh keeps the API audience (see OAU-011).
- Still open: step 2, one minter for all 10 sites; `/login`, account and federation sites already use client_id and match the rule, but never accept an API audience; device/CIBA requests cannot carry an API audience yet.

## Fix 2026-11-28
Branch `worktree-agent-a9d751bb357a11fd8` (commits 53279350..ba862365, not pushed).

What changed:
- One minter: `jwt.Minter` (`internal/platform/jwt/minter.go`). It owns `iss` (`jwt.TokenIssuer`) and `aud` (the verified API audience, else the client_id). `jwt.TokenRealm(tenantName, tenantID)` is the one realm rule (tenant name, else `tenant:<id>`).
- Every flow calls it through an `AccessTokenMinter` consumer interface in its own `deps.go` (authn, user, idp, mfa, federation, oauth). It is wired once in `internal/app/services.go` (`tokenMinter := jwt.Minter{}`) and passed through the constructors of: oauth token, device, CIBA and token-exchange services; idp federation service; WIF service; mfa service; user account service; authn login, magic-link, SMS-login and registration services.
- Deleted: the per-package mint seams `oauthTokenGenerateAccessTokenWithOptionsContext`, `oauthTokenExchangeGenerateAccessTokenWithOptionsContext`, `idpGenerateAccessTokenWithOptionsContext`, `wifGenerateAccessToken`, `accountGenerateAccessTokenWithContext` (dead) and `accountGenerateAccessTokenWithOptionsContext`, `generateStepUpAccessToken`. Tests stub a function-field `mockAccessTokenMinter` on the service.
- Realm helpers: `accountTokenRealm` is deleted. `tokenRealm` (oauth), `federationTokenRealm` (idp) and `authnTokenRealm` (authn) are now only mappings of each package's client projection onto `jwt.TokenRealm`; the rule itself exists once.
- Acceptance check: `grep -rn GenerateAccessToken internal --include=*.go` outside `internal/platform/jwt` returns only comments; `tests/arch` `TestOnlyTheMinterMintsAccessTokens` enforces it with an empty allow-list.

Behaviour preserved (one commit per site; claim tests passed before and after each move):
- Existing pins, unchanged: `service_token_minted_claims_test.go`, the federation token tests and the client_credentials / device / CIBA `iss` tests. `service_token_audience_test.go` keeps its assertions, but its `captureAud` helper now reads `aud` from the token the real minter signs, because the seam it swapped is gone.
- New pins written before each move: `TestTokenRealm` (oauth), `TestFederationTokenRealm` (idp), the "control: the minted token's claims" case in `TestExchangeWorkloadToken_ClientTenantMustMatchFederation` (WIF), `TestMFAService_VerifyStepUp_MintedClaims` (checked against the unmoved code with `go test -overlay`), `TestAccountService_generateTokenResponse_MintedClaims`, `TestTokenHelper_GenerateTokenSetWithAuthContext_MintedClaims`, and the minter unit tests `TestMinter_MintAccessToken` / `TestTokenRealm` (platform/jwt).
- Two code paths changed that are equivalent in practice: (1) token exchange and step-up read `iss` through `jwt.TokenIssuer` instead of raw `config.AppPublicHostname`; the value is the same because config normalises it. (2) authn's last-resort realm fallback (the client identifier, used only when neither the client's tenant nor its IdP's tenant was loaded) is now `tenant:<id>`. That path cannot be reached: every client read preloads `Tenant`, and `tenant_id` is NOT NULL.

Still open:
- The account recovery login (`user/service_account.go`) still uses the client identifier as its realm, because its client projection has no tenant name (marked as a `shortcut:` in the code). Token exchange compares `provider_id` with the tenant realm, so it rejects these tokens. The fix needs the tenant name in the user client projection, and it changes a claim, so the owner must decide.
- The per-flow `tenant_id` stamping (authn's policy placeholder, oauth's `TenantUUID`, WIF's federation tenant) is still decided in each flow. It was not folded into the minter because it differs by design per flow.
- Device, CIBA and `/login` still cannot request an API audience (owner decision, as before).

## Fix 2026-11-28
Commit 4c187a1a (branch `worktree-agent-a6ca211bbddc57e9e`). Account recovery login now uses the standard realm rule.
- `user.Client` gained a `Tenant *Tenant` relation, and the recovery-login lookup (`app/adapters_user.go` `FindByClientIDAndIdentityProvider`) preloads it. `generateTokenResponse` computes `realm := jwt.TokenRealm(tenantName, accountClientTenantID(client))`, the same rule every other user mint uses. The `shortcut:` comment is gone. The access, ID and refresh tokens all carry this realm, so token exchange (which compares `provider_id` with the tenant realm) accepts them.
- Claim change: `provider_id` on recovery-login tokens was the client identifier and is now the tenant name (or `tenant:<id>`).
- Tests: `TestAccountService_generateTokenResponse_MintedClaims` now asserts `provider_id == "acme"`, plus a sub-test for `tenant:<id>` when the tenant was not loaded. Both fail on the old code (overlay). `TestUserClientRepo_FindByClientIDAndIdentityProvider_LoadsTenant` (app, sqlmock) pins the preload.
- Packages: user, app, tests/arch pass.

## Fix 2026-11-28 (follow-up)
Commit 58777e5b. Lead decision applied: one tenant_id rule, and device/CIBA take an API audience.
- `jwt.AccessTokenRequest` gained `TenantUUID`. `jwt.Minter` copies the options and sets `tenant_id` from it on EVERY access token; it beats `Options.TenantUUID` and any `ExtraClaims["tenant_id"]`. Every mint site passes the tenant: authn (`token_helper.go`), account recovery login, federated login, oauth code/refresh, client_credentials, device, CIBA, token exchange (all via `oauth.tokenTenantUUID`), WIF (the federation's tenant, already fail-closed) and step-up (the tenant of the session token being elevated; before, the step-up token carried no `tenant_id`).
- The tenant's `additional_access_token_claims: ["tenant_id"]` is no longer needed for access tokens: the authn placeholder and the oauth policy case are deleted. ID tokens still follow the policy. The IAM-016 service-token special case folded into the one rule.
- Device authorization and CIBA initiation read `audience` / `resource` (RFC 8707), verify with `resolveRequestedAudience` → `VerifyClientAudience` (same client→API rule as the code grant; `invalid_target` otherwise), store it on the new `audience` column, and pass it to `generateTokens`, so `aud`, `permissions` and the refresh family's audience follow the code-grant rule. First-party `/login` stays client-scoped.
- If the tenant cannot be resolved (no resolver wired, unknown id) the claim is omitted, as before; the minter does not refuse.
- Tests: `TestMinter_MintAccessToken/tenant_id_is_the_request's_tenant...`, `TestGenerateTokens_AlwaysStampsTenant` (oauth), `TestTokenHelper_GenerateTokenSetWithAuthContext_StampsTenantClaim/policy_omits_it` (authn), `TestMFAService_VerifyStepUp_MintedClaims` (tenant_id assert), `TestDeviceAuthorize_Audience`, `TestCIBAInitiate_Audience`, `TestDeviceAndCIBAExchange_StoredAudienceIsTheTokenAud`. The tenant tests fail with the minter's stamping line removed; the audience tests cannot compile/pass on the old code.
- DB: `oauth_device_codes.audience TEXT` and `oauth_ciba_requests.audience TEXT` (create migrations 066/067 edited in place). Existing dev DB: `ALTER TABLE oauth_device_codes ADD COLUMN audience TEXT; ALTER TABLE oauth_ciba_requests ADD COLUMN audience TEXT;`
- Packages: platform/jwt, authn, oauth, mfa, user, idp, federation, migration, app, tests/arch pass.
