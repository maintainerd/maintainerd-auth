# TST-004: Token federation paths are at 0 % (`ExchangeWorkloadToken`, `MultiIssuerAuthMiddleware`, `ResolveFederatedPrincipal`)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/federation/service_workload_exchange.go`, `internal/platform/middleware/multi_issuer_middleware.go`, `internal/idp/service_federated_principal.go`, `internal/server/router.go:213-216,413-470` |

## Summary
Three code paths accept a **foreign, attacker-presentable JWT** and turn it into local authority. None of them is tested end to end.

1. **Workload identity exchange.** `ExchangeWorkloadToken` (`service_workload_exchange.go:125`) is an unauthenticated RFC 8693 exchange. It peeks the unverified `iss`, verifies against discovered JWKS with `SkipClientIDCheck: true` (`:162`), then relies on `matchFederation` for audience and subject. It mints an access token for the mapped client.
2. **Mode-B bearer federation.** `MultiIssuerAuthMiddleware` (`multi_issuer_middleware.go:74`) is mounted on the **entire public router** whenever federation is configured (`router.go:213-216`). For first-party issuers it validates with `jwtlib.ValidateTokenWithContext` (`:107`), the *untyped* validator. That is not the `ValidateAccessTokenWithContext` that `JWTAuthMiddleware` uses to stop ID tokens being used as bearers (`jwt_middleware.go:113`). Today this is masked, because every route group re-runs `JWTAuthMiddleware` (46 usages across `internal/*/routes.go`). No test pins that masking, so a single route that relies on the claims or AuthContext set here would accept an ID token. The same masking also means no test proves a Mode-B foreign token is ever accepted on any route.
3. **Federated principal resolution.** `ResolveFederatedPrincipal` / `validateAudience` (`service_federated_principal.go:31,135`) skip audience validation when `audAllowed == nil` (`:61`). They also JIT-provision users.

## Current state
- `go tool cover -func`: `ExchangeWorkloadToken 0.0%`, `MultiIssuerAuthMiddleware 0.0%`, `peekIss`/`peekIssAndClaims 0.0%`, `ResolveFederatedPrincipal 0.0%`, `resolveFederatedPrincipal 0.0%`, `validateAudience 0.0%`, `federation/repository_workload_identity_federation.FindActiveByIssuer 0.0%`.
- Helpers **are** well tested:
  - `security_workload_exchange_test.go` covers reserved-claim dropping (`:20-104`), subject-pattern breadth (`:121-176`), match-time skip of broad patterns (`:179-224`) and cross-tenant ambiguity (`:225+`).
  - `multi_issuer_first_party_test.go` covers `isFirstPartyIssuer`.
- No test composes them into the actual exchange, so the ordering and wiring of the guards is unproven.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Workload JWT from a registered issuer, valid signature, matching audience and subject pattern, active client in the same tenant | access credential for the mapped client; `act.sub` = workload subject; reserved claims untouched; audit `RecordExchange` called with the issued JTI | ⬜ Todo |
| 2 | Same, but signed by an **unregistered key** (the attacker controls `iss` text only) | `invalid_grant` "signature or claims are invalid"; nothing minted | ⬜ Todo |
| 3 | `iss` of a registered issuer, but the attacker hosts a look-alike discovery doc (issuer mismatch in discovery) | rejected by the go-oidc issuer check | ⬜ Todo |
| 4 | Valid JWT, audience not in any federation (`SkipClientIDCheck` means audience is enforced **only** by `matchFederation`) | `invalid_grant` "no workload identity federation matches" | ⬜ Todo |
| 5 | Expired / `nbf` in the future / `alg: none` / HS256 using the JWKS `n` as secret | rejected each | ⬜ Todo |
| 6 | Two tenants register the same issuer and audience with overlapping subject patterns | `invalid_grant` "ambiguous"; never picks one | 🟨 Partial (matcher tested, not via exchange) |
| 7 | Mapped client disabled, deleted, or in another tenant than the federation | `invalid_grant` (`service_workload_exchange.go:199-212`) | ⬜ Todo |
| 8 | Requested `scope` beyond the client's allowed scopes; requested `audience` not allowed | `invalid_scope` / audience error | ⬜ Todo |
| 9 | Multi-issuer: a first-party **ID token** presented as Bearer on (a) a route with `JWTAuthMiddleware` and (b) a test route mounted with only the multi-issuer + `UserContextMiddleware` | (a) 401; (b) **must be 401**. Pins the fix: switch `:107` to `ValidateAccessTokenWithContext`, or keep the route-table invariant from TST-008 | ⬜ Todo |
| 10 | Multi-issuer: a first-party refresh or step-up-challenge JWT as Bearer | 401 | ⬜ Todo |
| 11 | Multi-issuer: a foreign JWT whose `iss` maps to an IdP with `AllowTokenFederation=false` or `status != active` | 401, before any principal resolution | ⬜ Todo |
| 12 | Multi-issuer: a foreign JWT, IdP allowed, `aud` not in `IDPAllowedAudience` | 401 | ⬜ Todo |
| 13 | Multi-issuer: a foreign JWT accepted, on a real route group (router-level test) | **decide and pin** whether Mode B is supported on `/account`, `/profile` etc. given the route-level `JWTAuthMiddleware`. Today it is unproven either way | ⬜ Todo |
| 14 | Multi-issuer: the `iss` cache (5 min) does not keep honouring an IdP after it is disabled | after disable plus TTL, 401 (fake clock) | ⬜ Todo |
| 15 | Multi-issuer: a DPoP-bound first-party JWT without a proof via this path | 401 `DPoP error="invalid_token"` | ⬜ Todo |
| 16 | `ResolveFederatedPrincipal` with `audAllowed == nil` | **decide and pin** fail-closed (401) | ⬜ Todo |
| 17 | `ResolveFederatedPrincipal` with `token_use` = `access` (Cognito style) | 401 "token_use must be 'id'" | ⬜ Todo |
| 18 | JIT disabled and a new external subject | refused; no user row | ⬜ Todo |
| 19 | External subject whose **verified** email collides with an existing local user | collision surfaced; never silently merged | ⬜ Todo |

## Harness / tooling needed
- Reuse the `httptest` discovery + JWKS server pattern from `idp/service_federation_test.go:1785-1817` (`rsaPublicJWK`).
- Function-field fakes for `FederatedIDPLookup`, `FederatedAudienceLookup`, `FederatedPrincipalResolver` and `FederatedUserContextLoader`.
- Router-level cases 9 and 13 need `buildPublicRouter` with a fake `Application`, as in `first_party_boundary_test.go:53`.

## Done when
- [ ] The three entry points are ≥ 95 % covered
- [ ] An ID token cannot authenticate via `MultiIssuerAuthMiddleware` (test plus code change, tracked with the security area)
- [ ] Mode-B support on real routes is either proven by a test or explicitly documented as unsupported

## Related
SECURITY-TEST-MATRIX rows 6, 30; guard-mutation rows 12, 20; TST-007, TST-008, TST-014.

## Re-audit 2026-11-28
Case 7 confirmed by measurement: disabling `service_workload_exchange.go:211` (`client.TenantID != fed.TenantID`) leaves `./internal/federation/` green. Package unit coverage is still 39.2 % (unchanged).

## Fix 2026-11-28
Tests only. Added `internal/federation/service_workload_exchange_flow_test.go`:
- `TestExchangeWorkloadToken_ClientTenantMustMatchFederation` (cases 1 and 7) drives the real `ExchangeWorkloadToken` end to end. A real RS256-signed workload JWT is verified by go-oidc against an `httptest` JWKS, with discovery stubbed through the existing `wifNewProvider` seam. The federation is matched by aud and subject pattern, and the client is read from sqlmock.
  - Control: the federation's own tenant's client gets a token, and the mint is called once.
  - A client in another tenant gets `invalid_grant` "does not belong to this federation's tenant", and nothing is minted.
  - Kills M40 (`service_workload_exchange.go` `client.TenantID != fed.TenantID`), which survived the re-audit.
- `TestFederationResolveAndValidate_RefusesRestrictedAddresses` (TST-006 case 1, see there).

Left open (Partial): cases 2–6 and 8 (wrong key, look-alike discovery, audience, exp/nbf/alg, scope) can reuse the same fixture. Cases 9–15 (`MultiIssuerAuthMiddleware`) and 16–19 (`ResolveFederatedPrincipal`) are not started.

## Fix 2026-11-28
Not advanced this pass (time went to TST-011/003). Cases 2–6 and 8 can reuse `service_workload_exchange_flow_test.go`'s fixture.

## Fix 2026-11-28 (sweep 3)
Tests only. `internal/federation/service_workload_exchange_negative_test.go` `TestExchangeWorkloadToken_Refusals` on the case-1 fixture (real JWKS, go-oidc verify, federation match, client read), each asserting that nothing is minted:
- case 2: signed by a key the issuer does not publish (same kid);
- case 4: an audience no federation trusts;
- case 5: expired beyond the skew, `alg: none`, HS256 keyed with a public JWKS value;
- case 7: mapped client inactive, and deleted;
- case 8: scope beyond the federation ∩ client allow-list → `invalid_scope`.
Guard M40 is in the curated mutation run.

Left open: case 3 (look-alike discovery: needs the real `oidc.NewProvider` past the SSRF dialer, which refuses loopback test servers), case 6 via the exchange, cases 9–19 (multi-issuer and `ResolveFederatedPrincipal`).

## Fix 2026-12-03
Not advanced this pass. Plan: case 3 needs provider discovery to reach an httptest issuer, which the SSRF-safe dialer refuses (loopback); reuse an `idpHTTPClientFactory`-style seam if one covers `oidc.NewProvider` in the federation package, otherwise it needs a test seam in production code (owner). Cases 9–19 (multi-issuer, `ResolveFederatedPrincipal`) can reuse the case-1 fixture in `service_workload_exchange_negative_test.go`.

## Fix 2026-12-04
Cases added:
- Case 3: `internal/federation/service_workload_exchange_discovery_test.go` `TestExchangeWorkloadToken_LookAlikeDiscovery`: real go-oidc discovery (`wifNewProvider` not stubbed, `federationHTTPClientFactory` pointed at a TLS test server); the document declares another issuer → `invalid_grant` "the token issuer could not be verified", its JWKS is never fetched, nothing minted, no client read.
- Case 6: `TestExchangeWorkloadToken_AmbiguousAcrossTenants`: two tenants' federations (same issuer and audience, overlapping subject patterns) both match one valid token → `invalid_grant` "ambiguous", no client read, nothing minted.
- Case 9: already pinned (`multi_issuer_middleware.go` now uses `ValidateAccessTokenWithContext`; `TestMultiIssuerAuthMiddleware_NegativeCacheAndNilPrincipal/first-party_ID_token_is_not_a_bearer`, step-up/logout JWTs in `TestMultiIssuerAuthMiddleware_RejectsNonAccessFirstPartyTokens`).
- Cases 11, 12: `internal/platform/middleware/multi_issuer_federation_test.go` `TestMultiIssuerAuthMiddleware_FederationGates`: IdP with `AllowTokenFederation=false` or inactive → 401 before audience lookup and principal resolution; the allow-list handed to the resolver admits only configured audiences (not foreign, not empty); a resolver refusal → 401 with no user context loaded.
- Case 14: `TestMultiIssuerTokenCache_Expires`: a cached IdP expires after the TTL (5 min in production; no clock seam in the middleware, so the cache is tested directly with a short TTL).
- Case 15: `TestMultiIssuerAuthMiddleware_DPoPBoundFirstPartyToken`: a DPoP-bound first-party access token through this middleware alone, as Bearer or as DPoP without a proof → 401 `invalid_token`, handler not reached. (The existing source-text guard `TestEveryTokenEntryPointEnforcesTheBinding` skipped this file because it no longer names `ValidateTokenWithContext`.)
- Cases 16–19: `internal/idp/service_federated_principal_test.go` `TestResolveFederatedPrincipal_Refusals`: nil allow-list, foreign `aud`, foreign `azp`, `token_use=access`, JIT disabled for a new subject, email collision (verified and unverified) → refused, no user or identity row written.

**Bug found and fixed** (commit `fix(idp): a federated principal with no audience allow-list is refused`): `internal/idp/service_federated_principal.go:64` skipped the audience check when `audAllowed == nil` (fail-open). Now fail-closed, as the ticket decided. Case-16 subtest failed before. Two existing tests that passed `nil` now pass the allow-list the middleware would.

**Tests:** unit `go test -p 1 ./internal/federation ./internal/idp ./internal/platform/middleware`.

**DB:** none

## Fix 2026-12-05
Case 13 closed as decided (owner decision D5, ADR-0004): Mode B on real route groups is not supported; upstream tokens are exchanged through RFC 8693 first. Case 10 stays as previously recorded (reduces to the step-up/logout JWTs already covered).

**Tests:** none added for case 13 (decision, not behaviour).

**DB:** none
