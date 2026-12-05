# OAU-006: The idp_hint broker path issues authorization codes without consent, without the PKCE/grant checks, and drops the requested audience

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28) — including the step-up bypass: the federated session is created with acr "1" and no MFA check (`internal/idp/service_federation.go:1314-1316`) |
| Mode | Both |
| Component | `internal/oauth/handler_authorize.go`, `internal/oauth/service_broker.go` (`StartBroker`, `HandleCallback`, `BrokerResume`) |
| Standard | OIDC Core §3.1.2.4 (consent), RFC 7636 / RFC 9700 §2.1.1 (PKCE), RFC 8707 |

## Summary
When `/oauth/authorize` carries `idp_hint`, it short-circuits to `StartBroker`, and the upstream callback calls `issueAuthorizationCode` directly. None of the checks that `Authorize()` performs run on this path: no consent check (`needsConsent` / consent challenge) for clients with `require_consent=true`, no tenant PKCE policy (`RequirePKCE`), no `authorization_code` grant / `response_type` check, no step-up (`RequiredACR`) or `acr_values`/`max_age`, and the `audience`/`resource` the client asked for is never stored, so the resulting token is addressed to the client instead of the API.

## Evidence
`internal/oauth/handler_authorize.go:92-107` — `idp_hint` bypasses session/consent handling and goes straight to `StartBroker`.

`internal/oauth/service_broker.go:58-160` (`StartBroker`) validates only client status, redirect URI and the connection; the persisted broker session (`:134-149`) has no audience/resource/max_age/acr/prompt fields:
```go
session := &OAuthBrokerSession{
    ...
    AppRedirectURI:         req.RedirectURI,
    AppState:               ptr.PtrOrNil(req.State),
    AppScope:               parseScopeFields(req.Scope),
    AppNonce:               ptr.PtrOrNil(req.Nonce),
    AppCodeChallenge:       ptr.PtrOrNil(req.CodeChallenge),
    AppCodeChallengeMethod: ptr.PtrOrNil(req.CodeChallengeMethod),
```
`internal/oauth/service_broker.go:385-394,428` (`HandleCallback`) rebuilds the request from those fields and issues the code with no consent decision:
```go
redirectURL, oerr = txSvc.issueAuthorizationCode(ctx, appClient, resolved.UserID, req, brokerSessionUUID)
```
`BrokerResume` (`:464-560`, issuance at `:545`) does the same. Compare the full pipeline in `internal/oauth/service_authorize.go:277-375` (PKCE policy, MFA, acr/max_age, grant, response_type, scope, consent). Scope allow-listing is re-checked at the token endpoint (`service_token.go` `validateClientAllowedScopes`), so scopes are bounded — but consent is never asked.

## Impact / failure scenario
- Third-party client M (require_consent=true, allowed scopes include `offline_access` and API scopes) sends users to `/oauth/authorize?client_id=M&idp_hint=google&scope=openid offline_access api:write…`. After Google login the user lands back on M with a code — no consent screen ever shown — and M receives an offline refresh token for those scopes.
- SPA using the Auth0 pattern (`audience=https://api…` on /authorize) plus social login gets an access token with `aud=<client_id>` → API returns 401.
- Tenant policy `require_pkce=true` for a confidential client is not enforced on the broker path (code issued without a challenge).
- If the client/tenant requires `acr=2`, the broker path issues the code anyway (unless the idp layer independently enforces MFA — runtime check needed).

## Root cause
The broker leg re-implements code issuance instead of resuming the standard authorization pipeline after the user is identified.

## Recommended fix
- At `StartBroker`, run the same pre-validation as `Authorize` (grant, response_type, scope allow-list, PKCE policy, audience via `resolveAuthorizeAudience`) and persist the full original request (audience, resource, max_age, acr_values, prompt, nonce) — e.g. as an `OAuthAuthorizeRequest` row referenced by the broker session.
- At `HandleCallback` / `BrokerResume`, call the shared post-authentication pipeline (`Authorize` with the resolved user and federated session) so consent (`createConsentChallenge` → redirect to the SPA consent page), step-up and audience binding apply uniformly.
- Alternative: route every idp_hint login through the identity SPA's first-party broker (as `OAuthAuthorizePage` already does for downstream console flows), then resume `/authorize` from the established IdP session.

## Acceptance criteria
- [ ] idp_hint login for a client with `require_consent=true` and no prior grant shows the consent screen before a code is issued.
- [ ] A code issued via the broker carries the authorize-time audience; the token's `aud` is the API.
- [ ] PKCE policy, grant/response_type checks and step-up requirements apply identically with and without `idp_hint`.

## Tests to add
- Service test: `HandleCallback` for a consent-requiring client with no grant → consent challenge, not a code.
- Service test: `StartBroker` with `audience` → code minted on callback has `Audience` set.
- `StartBroker` for a RequirePKCE client without `code_challenge` → `invalid_request`.

## Related
OAU-001 (consent bypass via bearer tokens), OAU-011 (audience lost on refresh), OAU-018 (PAR drops params). Area 03 (MFA on federated login), area 06 (broker user provisioning).

## Re-audit 2026-11-28
Step-up part re-checked: `ResolveBrokerUser` (`internal/idp/service_federation.go:1205`) records the broker session with `AMR: ["federated"], ACR: "1"` (`:1314-1316`) and runs no MFA step, and `StartBroker`/`HandleCallback` never evaluate `RequiredACR`. A tenant that enforces MFA (`RequiredACR = "2"`) therefore gets codes issued from acr=1 federated sessions on this path. Also re-confirmed: no request-host tenant binding in `StartBroker` (contrast `service_authorize.go:267-275`). Mitigation worth keeping in mind when fixing: the identity SPA already reroutes downstream `idp_hint` requests through a first-party broker + normal authorize (`web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx:94-121`), so the direct path is reached mainly via the API URL discovery advertises (OAU-002) or when the SPA's surface client is unknown.

## Fix 2026-11-28
- **MFA bypass closed.** Every federated session is acr=1 with no second factor, so a tenant whose MFA mode is `enforced` (session policy `RequiredACR="2"`) now refuses federated sign-in instead of minting one:
  - `idp.federationService.refuseWhenMFAEnforced` runs at the top of `ResolveBrokerUser` (before the upstream exchange, so nothing is provisioned) and in `generateTokens` (the shared minting point for `ExchangeOAuth2Code`, `ExchangeExternalToken` and SAML). Answer: 401 "requires multi-factor authentication"; `HandleCallback` maps it to `access_denied` with that reason.
  - `StartBroker` also refuses (`access_denied`) when the client's effective policy needs acr 2, which also covers a per-client `required_acr=2` override.
- **Audience carried.** `StartBroker` validates `audience`/`resource` with `resolveAuthorizeAudience` (fails fast as `invalid_target`) and stores it in the new `oauth_broker_sessions.app_audience` column; `HandleCallback` and `BrokerResume` put it back on the rebuilt request, so the code (and token `aud`) is the API.
- **PKCE policy** (`validateOAuthPKCE` with the tenant/client `RequirePKCE`) now runs at `StartBroker`, as in `Authorize`.
- Preserved: social login for tenants with MFA `optional`/`disabled` is unchanged; account-link and the SPA first-party broker flow unchanged.
- Migration: `068_create_oauth_broker_sessions_table.go` gains `app_audience TEXT`. Existing dev DB: `ALTER TABLE oauth_broker_sessions ADD COLUMN app_audience TEXT;`
- Tests: `TestFederationService_MFAEnforcedTenantRefusesFederatedLogin` (idp), `TestOAuthAuthorizeService_StartBroker_Policy`, `TestOAuthAuthorizeService_HandleCallback_CarriesAudience` (oauth). All fail against the old code (overlay).
- Left open: consent on the broker path (`require_consent` clients), grant/response_type check, `acr_values`/`max_age`. Users of MFA-enforced tenants can no longer use social/SAML login until a federated MFA step exists — that is the intended fail-closed trade-off, but SAML users of such tenants are affected too.

## Fix 2026-11-28 (sweep)
- Not changed. Consent for `require_consent` clients on the broker path, the grant/response_type check and `acr_values`/`max_age` remain; they need the broker resume to re-enter the authorize consent step.

## Fix 2026-11-28 (sweep 4)
- **MFA after federated sign-in (industry standard, Auth0/Keycloak).** A tenant with MFA `enforced` or a client whose effective policy requires acr 2 no longer refuses social login. `HandleCallback` decides from the app client's effective session policy (`RequiredACR == "2"`), asks `ResolveBrokerUser` for the user **without** creating a session (`mfaPending`), consumes the broker session, and issues the existing login MFA challenge via the new `authn.LoginService.FederatedMFAChallenge` (primary amr `federated`, bound to the app client). The browser goes to the identity app `/login?client_id=…&mfa_challenge=…&mfa_methods=…&mfa_totp_digits=…&return_to=/oauth/authorize?<original request>`. `LoginForm` opens the existing MFA step from those params; `/login/mfa/verify` creates the acr=2 session; `return_to` resumes the original authorize, so consent, step-up, PKCE and audience run through the normal `/authorize` pipeline. A user with no usable second factor is refused (fail closed, as for magic link).
- `StartBroker` no longer refuses MFA clients; it now also checks the `authorization_code` grant, `response_type` and the scope allow-list, like `Authorize`.
- **Consent:** `HandleCallback` never issues a code when `needsConsent` is true — it fails closed with `consent_required`. The identity SPA routes third-party `idp_hint` requests through its own broker and then `/authorize` (which shows consent), and the backend `/authorize` is JSON-only (OAU-002), so only a direct API call reaches this refusal.
- `max_age` needs nothing on this leg: a federated login is always fresh.
- Preserved: tenants/clients without required MFA keep one-hop social login; account linking unchanged; `idp` still refuses an enforced tenant when called without the MFA step (defence in depth); `/federation/token`, OAuth2-code exchange and SAML still refuse enforced tenants (no browser step available there; SAML brokering is IDP-017).
- Tests: `TestOAuthAuthorizeService_HandleCallback_MFARequiredRunsMFAStep`, `TestOAuthAuthorizeService_HandleCallback_ConsentRequiredFailsClosed`, `TestOAuthAuthorizeService_StartBroker_Policy/client_without_the_authorization_code_grant_is_refused` (oauth); `TestFederatedMFAChallenge` (authn); `TestFederationService_MFAEnforcedTenantRefusesFederatedLogin/broker_callback_with_the_MFA_step_pending_resolves_the_user_without_a_session` (idp). They fail on the old code (signature/behaviour).
- Unverified (npm not run): `web/identity/src/pages/login/components/LoginForm.tsx` (`federatedMfaChallengeFromParams`).
- Left open: `acr_values`/`prompt` are not stored on the broker session; the MFA-step session does not record `identity_provider_id`/upstream `sid`, so upstream back-channel logout does not find it.
- Also: the route guard now lets `/login?mfa_challenge=…` render for a signed-in browser (see OAU-014).

## Fix 2026-12-03
- **acr_values on the broker leg:** `StartBroker` stores the app's `acr_values` (`oauth_broker_sessions.app_acr_values`). At the callback, a request that a federated (acr 1) sign-in cannot satisfy also turns on the MFA step (`acrValuesAccept`), and the resumed `/oauth/authorize` (the MFA step's `return_to`, and `BrokerResume`) carries `acr_values` again, so `/authorize` enforces it as for a direct login.
- `prompt=login`/`max_age` need nothing on this leg (an upstream sign-in is always fresh). `prompt=none` is refused before the broker starts (earlier fix).
- SAML and the per-tenant MFA: with IDP-017, SAML through `/authorize` gets the same MFA step, so MFA-enforced tenants can use SAML there. The standalone SAML exchange and `/federation/token` still refuse MFA-enforced tenants, which is intended: they have no browser step.
- DB: `ALTER TABLE oauth_broker_sessions ADD COLUMN app_acr_values TEXT;`
- Tests: `TestOAuthAuthorizeService_HandleCallback_ACRValuesRunMFAStep`, `TestAcrValuesAccept`.
- Left open: the acr-2 session created after the federated MFA step does not record `identity_provider_id`/upstream `sid` (the MFA challenge token would have to carry them), so an upstream back-channel logout does not find that session. A broker request with `prompt=consent` for a client that does not require consent gets no consent screen.

## Fix 2026-12-03
- **Session after the federated MFA step records the IdP and upstream `sid`:** `idp.ResolveBrokerUser` now returns the upstream `sid` when the MFA step is pending (`BrokerResolvedUser.UpstreamSID`, idp and oauth). `HandleCallback` → `brokerMFARedirect` passes the broker session's `identity_provider_id` and that sid to `FederatedMFAChallenge` (oauth `BrokerMFAChallenger`, app adapter and `authn.LoginService` gain the two parameters). The login MFA challenge carries them as signed claims `idp_id`/`idp_sid` (`jwt.GenerateLoginMFAChallengeTokenWithClaims`; an extra claim never overrides a reserved one). `CompleteMFALogin` reads them only when `primary_amr` is `federated` (`federatedSessionAttrs`) and the acr-2 session is created with `identity_provider_id` and `idp_session_id`, so `HandleOIDCBackchannelLogout` (by sid, or by sub through the provider) finds and ends it.
- **prompt=consent on the broker leg:** `StartBroker` stores the app's `prompt` (`oauth_broker_sessions.app_prompt`), and both request reconstructions carry it. `brokerNeedsConsent` applies `/authorize`'s rule (no covering grant, or `prompt=consent` for a client that asks consent, OAU-014). At the callback without MFA it fails closed with `consent_required`, as before for a missing grant. The MFA step's `return_to` carries `prompt=consent` (never `login`, which would loop the user who just signed in), so the identity app's `/oauth/authorize` shows the consent screen. `BrokerResume` (account-link confirmation) used to issue a code with no consent check at all: when consent is needed it now consumes the broker session and the link token and returns the identity app's `/oauth/authorize?…` URL, where the signed-in user sees consent.
- Preserved: clients without `require_consent` and requests without `prompt=consent` behave as before; magic-link and SMS challenges are unchanged; `prompt=none` with `idp_hint` is still refused before the broker starts.
- DB: `ALTER TABLE oauth_broker_sessions ADD COLUMN app_prompt TEXT;` (create migration 068 edited in place, model updated).
- Tests (fail without the fix, overlay): `TestCompleteMFALogin_FederatedSessionRecordsUpstream` (authn), `TestOAuthAuthorizeService_Broker_PromptConsent` (callback refusal, MFA `return_to` prompt and the provider/sid handed to the challenger, BrokerResume consent redirect). `TestFederatedMFAChallenge` updated for the new signature.
- Unverified: the identity SPA navigating to a `/oauth/authorize` RedirectURL returned by BrokerResume (npm not run; it already follows the RedirectURL).
