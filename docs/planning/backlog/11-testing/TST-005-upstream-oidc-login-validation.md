# TST-005: Upstream OIDC login (broker) has no negative id_token tests, no nonce-mismatch test, and the code exchange is at 0 %

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/idp/service_federation.go` (`validateOIDCToken`, `exchangeUpstreamCode`, `ResolveBrokerUser`, `linkOAuth2OnlyIdentity`, `fetchUserinfoClaims`), `internal/oauth/service_broker.go`, `internal/oauth/handler_callback.go` |

## Summary
"Sign in with Google, Entra, Okta, GitHub" depends on these steps:
- verifying the upstream id_token (signature, `iss`, `aud`, `exp`);
- checking the echoed `nonce`;
- binding the callback to the broker session (state + PKCE);
- deciding `email_verified` before linking to an existing local account.

Only the *happy path* and garbage-input cases of `validateOIDCToken` are tested. `exchangeUpstreamCode`, which holds the nonce check, is 0 %, and so is `ResolveBrokerUser`, which links the user. A regression could:
- set `SkipClientIDCheck`;
- drop the nonce comparison (`service_federation.go:1143`);
- trust `email_verified` from a provider that never verifies email.

Any of these would let an attacker log in as a victim through a federated IdP, and nothing would fail.

## Current state
- `service_federation_test.go:1729-1817` covers `validateOIDCToken` for discovery failure, empty `client_id`, `"bad-token"` and the valid path. There are **no wrong-aud, wrong-iss, expired, wrong-key or `alg` cases**.
- `go tool cover -func`: `exchangeUpstreamCode 0.0%`, `fetchUserinfoClaims 0.0%`, `ResolveBrokerUser 0.0%`, `linkOAuth2OnlyIdentity 0.0%`, `createBrokerSession 0.0%`, `oauth/service_broker.BrokerResume 0.0%`, `oauth/handler_callback.BrokerResume 0.0%`.
- `grep -rn "nonce mismatch" internal --include='*_test.go'` returns nothing.
- Good existing coverage: `resolveFederatedEmailVerified` (`:2858-2874`), `validateMicrosoftMultiTenantIssuer` (`:3003-3018`), account-link conflicts (`:1634-1653`, `authn/service_account_link_request_test.go:157-194`), identity-link expiry (`service_identity_link_test.go:89`).

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Upstream id_token with `aud` ≠ provider `client_id` | `validateOIDCToken` error | ⬜ Todo |
| 2 | `iss` ≠ discovered issuer (non-Microsoft) | error | ⬜ Todo |
| 3 | Expired (`exp` < now − skew) and `iat`/`nbf` in the future beyond `oidcSkewedNow` | error each (fake clock) | ⬜ Todo |
| 4 | Signed by a key not in JWKS; `kid` absent with multiple keys; `alg: none`; HS256 with the JWKS modulus as secret | error each | ⬜ Todo |
| 5 | Key rotation: first verify fails, re-discovery returns the new JWKS | success after one re-discovery; the provider cache is evicted once (`:1355-1364`) | ⬜ Todo |
| 6 | `exchangeUpstreamCode`: the provider returns no id_token for an OIDC IdP | 401 "provider did not return an id_token" | ⬜ Todo |
| 7 | Stored nonce empty (corrupted session) | 401 "missing nonce" | ⬜ Todo |
| 8 | id_token echoes a **different** nonce | 401 "provider token nonce mismatch" | ⬜ Todo |
| 9 | id_token omits nonce (LinkedIn behaviour) | accepted (documented exception), **and** the broker session single-use plus PKCE are still enforced (case 11) | ⬜ Todo |
| 10 | Upstream token-endpoint error / non-200 / malformed JSON | 401; no user created | ⬜ Todo |
| 11 | Broker callback replay: same `state` used twice; `state` from another browser session; expired broker session | second use rejected; foreign state rejected; expired rejected | ⬜ Todo |
| 12 | `ResolveBrokerUser`: an unverified email that equals an existing local user's email | **no** auto-link; collision or account-link flow is required | ⬜ Todo |
| 13 | `ResolveBrokerUser`: a verified email (provider sends `email_verified=true`) equals an existing user | the link-confirmation flow is triggered, not a silent merge (`handleEmailCollision`) | ⬜ Todo |
| 14 | GitHub/Facebook normalisation (`augmentGitHubEmails`, `normalizeFacebookClaims`, both 0 %) | only the **primary + verified** GitHub email is used; Facebook `email_verified` is defaulted only for that provider type | ⬜ Todo |
| 15 | Same external `sub` from IdP A (tenant 1) and IdP B (tenant 2) | resolved to different users; never cross-tenant | ⬜ Todo |

## Harness / tooling needed
- Extend the existing `httptest` discovery/JWKS fixture with multiple keys, rotation, and a forged-token builder (H6 in TESTING-STRATEGY).
- A fake for `idpOAuth2Exchange` / `idpOAuth2GetUserinfo` (hooks already exist, `service_federation_test.go:1824`).

## Done when
- [ ] Deleting `service_federation.go:1143-1145` fails a test
- [ ] `validateOIDCToken`, `exchangeUpstreamCode` and `ResolveBrokerUser` are ≥ 95 % covered
- [ ] Every `email_verified` decision path has a positive and a negative linking test

## Related
SECURITY-TEST-MATRIX rows 13, 29, 31; guard-mutation row 16; TST-003, TST-004.

## Fix 2026-11-28
Tests only. Added `internal/idp/service_federation_nonce_test.go`:
- `TestExchangeUpstreamCode_Nonce` drives the real `exchangeUpstreamCode`. A real discovery + JWKS `httptest` server signs the id_token, `validateOIDCToken` runs unstubbed, and only `idpOAuth2ExchangeWithPKCE` is stubbed to return the upstream token. It covers:
  - Matching nonce: accepted (case 8 control).
  - Different nonce: "provider token nonce mismatch" (case 8).
  - Absent nonce claim: accepted, the documented LinkedIn exception (case 9).
  - Empty stored nonce: "missing nonce" (case 7).
  - OIDC provider returning no id_token: refused (case 6).
- This makes the nonce-mismatch guard (guard row 16) fail a test when deleted.

Left open (Partial): cases 1–5 (negative `validateOIDCToken` aud/iss/exp/key/alg and rotation), 10–15 (`ResolveBrokerUser`, callback replay, GitHub/Facebook normalisation).

## Fix 2026-11-28
Not advanced this pass.

## Fix 2026-11-28 (sweep 3)
Not advanced beyond adding guard M16 (upstream nonce mismatch) to the curated nightly mutation run. Cases 1–5 and 10–15 remain.

## Fix 2026-12-03
Tests only.
- Cases 1–4: `internal/idp/service_federation_oidc_refusals_test.go` `TestValidateOIDCToken_Refusals` drives the real `validateOIDCToken` against a discovery + JWKS server publishing two keys. Refused: `aud` another client / an array without this client / missing (1); a foreign `iss` and `iss` with an extra path (2); expired beyond the skew, `exp` missing, `nbf` beyond the skew (3); a key not in the JWKS (same kid, and no kid with two keys), `alg: none`/`NONE`, HS256 keyed with the JWKS modulus and with the `n` value, a tampered payload (4). The baseline token verifies first; a no-kid token signed by a published key is accepted. Overlay check: setting `SkipIssuerCheck`/`SkipClientIDCheck`/`SkipExpiryCheck` fails 8 subtests.
- Case 5: `TestValidateOIDCToken_KeyRotation`. Evict-and-rediscover no longer exists (IDP-030 removed it); go-oidc refetches the JWKS on an unknown kid. Pinned: a token under the rotated-in key verifies after a JWKS refetch, and the retired key is refused once it is unpublished.
- Case 10: `TestExchangeUpstreamCode_UpstreamFailure` (400, 500, malformed JSON, transport error → error, no claims).
- Case 11: `internal/oauth/service_broker_callback_replay_test.go` `TestOAuthAuthorizeService_HandleCallback_RefusesReplayedOrForeignState`: unknown or consumed state (the lookup's `consumed_at IS NULL` predicate is asserted), expired session, state started for another IdP → `invalid_request`, before the upstream code is exchanged and with no code issued. Binding the callback to the starting browser is not done by the server; the relying party's own `state` check (RFC 6749 §10.12) covers a callback planted in another browser.
- Cases 12, 13, 15: already covered by `TestFederationServiceProvisionUser_UnverifiedEmailCollisionRefusesLink`, `..._VerifiedEmailCollisionFailsClosed` and `TestFederationService_SubFromAnotherIdPDoesNotResolveThatUser` (identity key is tenant + IdP + sub).
- Case 14: `internal/idp/provider_profiles_claims_test.go` `TestAugmentGitHubEmails` (primary verified first, else first verified, never an unverified one; lookup error or malformed body is a no-op) and `TestProviderNormalizers_EmailVerifiedDefault` (Facebook defaults a present email to verified, keeps an explicit false; GitHub and the OIDC providers get no default).
