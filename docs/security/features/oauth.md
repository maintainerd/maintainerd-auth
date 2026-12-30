# OAuth 2.0 / OpenID Connect — security self-audit

_The authorize, token, PAR, device, CIBA, logout and introspection endpoints._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

**Fixed in this audit:** OAU-CLIENTAUTH, OAU-REFRESH, OAU-DEVICE, OAU-DPOP.

## OAU-REDIRECT — Protected
*Seen in ~104 CVEs of comparable products.* Examples: CVE-2022-4361, CVE-2026-155592, CVE-2022-41559, CVE-2022-3782, CVE-2026-116672.

**Attack.** Send the authorization code or an error to an address the attacker controls, by a look-alike redirect_uri, an extra or duplicated parameter, or an error returned before the address is checked.

**Our control.** redirect_uri is matched exactly against the client's registered URIs before anything is written, and the same check runs on every error path; loopback is the only pattern allowed to vary (by port).

**Where.** `internal/oauth/service_authorize.go (validateRedirectURI), validation_authorize.go`

**Proof.** `TestAttack_OAU_A01_RedirectToTheAttacker`, `TestAttack_OAU_A02_ParameterPollution`, `OAuthAuthorizeService_validateRedirectURI`, `ValidateClientRedirectURI_LoopbackPort`, `Authorize_ErrorsAfterRedirectValidationGoToTheClient`

## OAU-CODE — Protected
*Seen in ~71 CVEs of comparable products.* Examples: CVE-2026-33757, CVE-2026-67336, CVE-2022-39222, CVE-2026-92289, CVE-2026-48717.

**Attack.** Redeem a stolen authorization code, redeem one code twice at once, or weaken PKCE at the start so a stolen code is enough.

**Our control.** PKCE S256 is required and cannot be downgraded to plain or dropped; a code is bound to its client and redirect_uri, redeemed once atomically, and a replay revokes the tokens it minted.

**Where.** `internal/oauth/service_token.go, pkce_policy.go, service_token_code_index.go`

**Proof.** `TestAttack_OAU_A03_StolenCode`, `TestAttack_OAU_A04_PKCEDowngrade`, `TestAttack_OAU_A05_RaceForTheSameCredential`, `ExchangeAuthorizationCode_PKCEDowngradeRefused`, `ExchangeAuthorizationCode_ConcurrentRedemptionIsInvalidGrant`, `CodeReplay_RevokesOnlyTheFamilyTheCodeMinted`

## OAU-STATE — Protected
*Seen in ~33 CVEs of comparable products.* Examples: CVE-2026-19349, CVE-2026-59099, CVE-2026-110862, CVE-2026-15612, CVE-2026-121802.

**Attack.** Tie a victim's browser to the attacker's sign-in (login CSRF), or replay a state/nonce from another browser.

**Our control.** The broker callback binds state and nonce to the browser that began the flow and refuses a replayed or foreign state.

**Where.** `internal/oauth/service_authorize.go (HandleCallback), handler_callback.go`

**Proof.** `OAuthAuthorizeService_HandleCallback_RefusesReplayedOrForeignState`, `OAuthAuthorizeService_HandleCallback_AccountLinkIsBrowserBound`

## OAU-CLIENTAUTH — Fixed in this audit
*Seen in ~62 CVEs of comparable products.* Examples: CVE-2026-76187, CVE-2025-9312, CVE-2022-39222, CVE-2026-92289, CVE-2026-92288.

**Attack.** Authenticate as a client without its secret: method none on a confidential client, a replayed client assertion, or an assertion addressed to another party.

**Our control.** token_endpoint_auth_method none is accepted only for public clients; a client is authenticated as its registered method; assertions must be addressed to this server, are single-use by jti, and are size- and lifetime-bounded.

**Where.** `internal/oauth/authentication.go, client_assertion_replay.go`

**Proof.** `AuthenticateOAuthClient_UnsupportedAuthMethod`, `OAuthTokenService_Introspect_PublicClientRefused`, `ValidateAssertionClaims_Security`, `ClientAssertionReplay_SharedStore`, `ClientAssertionReplay_JTIIsPerClient`

## OAU-SCOPE — Protected
*Seen in ~40 CVEs of comparable products.* Examples: CVE-2026-73644, CVE-2026-129497, CVE-2026-47839, CVE-2026-119129, CVE-2023-6837.

**Attack.** Obtain a token for scopes or permissions the client was never granted, or skip consent.

**Our control.** Requested scopes must be a subset of the client's allow-list; tokens carry only consented permissions; a wildcard scope is refused at registration.

**Where.** `internal/oauth/scope.go, service_consent.go, internal/client/client_matrix.go`

**Proof.** `ValidateRequestedScopesSubset`, `GenerateTokens_ConsentClientGetsOnlyConsentedPermissions`, `ExchangeClientCredentials_PermissionsFollowScope`

## OAU-REFRESH — Fixed in this audit
*Seen in ~71 CVEs of comparable products.* Examples: CVE-2026-9097, CVE-2026-53913, CVE-2026-129497, CVE-2022-23555, CVE-2026-92289.

**Attack.** Reuse a rotated refresh token, rotate one many times at once, use another client's refresh token, or keep refreshing after the user or client was disabled.

**Our control.** Refresh tokens rotate single-use with a bounded idempotent overlap; a replay outside it revokes the family; rotation is claimed in one step so a concurrent reuse cannot fork a session; refresh re-checks that the user and client are still active.

**Where.** `internal/authn/service_refresh.go`

**Proof.** `TestAttack_OAU_A06_RefreshTokenMisuse`, `ExchangeRefreshToken_ReuseRevokesFamily`, `ExchangeRefreshToken_LostRotationRaceIsInvalidGrant`, `RefreshFamily_AbsoluteLifetime`, `TokenGrants_RefuseInactiveUserOrEndedSession`

## OAU-DEVICE — Fixed in this audit
*Seen in ~18 CVEs of comparable products.* Examples: CVE-2026-119129, CVE-2024-38371, CVE-2026-49272, CVE-2026-109346, CVE-2026-45337.

**Attack.** Approve a device or CIBA request for someone else, auto-approve, guess a short user code, or poll an approved request for more than one token.

**Our control.** Device/CIBA approval is bound to the approving user and tenant, the user code is rate-limited, approval is consumed atomically so one approval mints one token, and CIBA refuses a client that cannot authenticate and caps unanswered approval emails per user.

**Where.** `internal/oauth/service_device.go, service_ciba.go`

**Proof.** `OAuthCIBAService_Initiate`, `DeviceAndCIBAExchange_StoredAudienceIsTheTokenAud`, `OAuthCIBAService_ApproveRequest`

## OAU-EXCHANGE — Protected
*Seen in ~38 CVEs of comparable products.* Examples: CVE-2025-34063, CVE-2026-9097, CVE-2026-9094, CVE-2026-155597, CVE-2026-1486.

**Attack.** Exchange a token for one addressed to another party, outliving the subject, or for scopes/audiences never granted.

**Our control.** Token exchange needs the grant, accepts only this server's tokens, keeps the same tenant, binds the actor to the client, never outlives the subject token, and the audience must be granted.

**Where.** `internal/oauth/service_token_exchange.go`

**Proof.** `OAuthTokenExchangeService_SubjectTokenBinding`, `OAuthTokenExchangeService_Audience`, `TokenExchange_KeepsTheDPoPBinding`, `OAuthTokenExchangeHandler_WorkloadIdentityTargetIsValidated`

## OAU-DCR — Protected
*Seen in ~53 CVEs of comparable products.* Examples: CVE-2026-59354, CVE-2026-22752, CVE-2026-92289, CVE-2026-15572, CVE-2026-116672.

**Attack.** Use dynamic registration or PAR to make the server fetch an internal address (jwks_uri/request_uri), register a client with more authority than the caller, or reuse a request_uri.

**Our control.** Registration is on the control plane only, behind a permission and the caller's tenant; jwks_uri/request fetches go through the SSRF-guarded transport; PAR request_uris are single-use and client-bound.

**Where.** `internal/oauth/service_register.go, client_jwks.go, service_par.go`

**Proof.** `ClientJWKSResolveAndValidate_RefusesRestrictedAddresses`, `ClientJWKSResolveAndValidate_DNSRebinding`, `OAuthPARService_ConsumeRequestURI`, `OAuthAuthorizeRequestDTO_RejectsJAR`

## OAU-DPOP — Fixed in this audit
*Seen in ~10 CVEs of comparable products.* Examples: CVE-2025-9312, CVE-2025-59420, CVE-2026-92855, CVE-2026-90997, CVE-2026-97846.

**Attack.** Use a token bound to a device key without the proof, replay one proof many times at once, or present a weak proof key.

**Our control.** A DPoP-bound token is refused without a matching proof; the proof's jti is claimed in one step (single-use), bound to its key thumbprint and remembered past the allowed clock skew; RSA proof keys under 2048 bits are refused.

**Where.** `internal/platform/dpop/dpop.go, keys.go`

**Proof.** `TestAttack_OAU_A11_ParallelProofReplay`, `TestDPoPNonce_ReplayAtTheTokenEndpoint`, `ExchangeRefreshToken_DPoPBinding`, `ClientCredentials_DPoPProofBindsTheToken`

