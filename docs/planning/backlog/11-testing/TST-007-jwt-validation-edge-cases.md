# TST-007: JWT validation edge cases are untested (expiry and leeway, PS384, foreign `iss`, `aud`, step-up freshness, non-access types)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit · Fuzz |
| Component | `internal/platform/jwt/jwt.go`, `internal/platform/middleware/jwt_middleware.go` (`JWTAuthMiddleware`, `RequireStepUp`), `internal/platform/middleware/optional_auth_middleware.go` |

## Summary
`ValidateTokenWithContext` is the root of trust for every REST and gRPC request. Its tests cover algorithm confusion (HS256), the wrong RSA variant (RS384), an unknown `kid`, and every required claim.

Nothing tests **time**: no expired, not-yet-valid, or leeway-boundary token is ever validated. A change such as `jwtlib.WithoutClaimsValidation()`, a leeway of hours, or a parser upgrade that changes defaults would keep expired tokens alive forever, with a green build.

The PSS branch accepts only PS256 (`jwt.go:1099`), but no PS384/PS512 token is ever presented. The step-up freshness window in `RequireStepUp` (`jwt_middleware.go:257`) is never exercised, so a stale acr=2 token could pass sensitive routes indefinitely.

## Current state
- `jwt_test.go` and `jwt_coverage_test.go`: no `Add(-…)` on `exp`, and no `nbf`. `grep -n "Add(-" jwt_test.go` returns nothing.
- `jwt_middleware_test.go:218,259` use `Add(-time.Second)` only for `iat`.
- `jwt_test.go:441` (kid), `:467` (HS256), `:490` (RS384), `:514-631` (claims): good.
- The issuer allow-list (`validateIssuerClaim`, called at `jwt.go:1181`) lives in a permission-blocked file. The readable tests only register issuers (`jwt_test.go:52-62`) and never assert that a **foreign** issuer is refused.
- `aud`: only non-empty is checked (`jwt.go:1168`). Whether a resource-server audience is enforced anywhere for internal APIs is untested.
- `TestRequireStepUp` (`jwt_middleware_test.go:314-345`) never sets `Iat`. The tenant step-up TTL reader (`SetStepUpTTLReader`) is 0 %.
- `TestJWTAuthMiddleware_RejectsNonAccessTokens` (`:255`) covers id, refresh and unlabelled tokens. It does not cover the step-up challenge JWT (`GenerateStepUpChallengeToken`) or the logout JWT (`GenerateLogoutToken`, 0 %), both signed by the same key.
- `ParseTokenUnverified` (`jwt.go:1200`) is 0 %. It is used for routing decisions, so it must never be trusted for authorization.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Access JWT with `exp = now − 31 s` (leeway 30 s) | `ValidateToken` error; `JWTAuthMiddleware` 401 | ⬜ Todo |
| 2 | `exp = now − 29 s` | accepted (pins the leeway; fake clock or a `jwtlib.WithTimeFunc` seam) | ⬜ Todo |
| 3 | `nbf = now + 31 s`; `iat = now + 1 h` | rejected | ⬜ Todo |
| 4 | `exp` as a string, `exp` missing, `exp` = 0, `exp` = 1e20 | rejected / rejected / rejected / accepted-but-bounded (decide and pin) | ⬜ Todo |
| 5 | PS384 and PS512 signed with the real key | "unexpected RSA-PSS signing method" | ⬜ Todo |
| 6 | `alg: none` with an empty signature; `alg: NONE`; `alg` missing | rejected | ⬜ Todo |
| 7 | ES256 / EdDSA header with any key; a JWK embedded in the header (`jwk`/`jku`/`x5u` header injection) | rejected; the header key is never used | ⬜ Todo |
| 8 | Correctly signed, `iss` = `https://evil.example` (not allow-listed) | rejected (pins the tenant-confusion defense described at `jwt.go:1172-1176`) | ⬜ Todo |
| 9 | Empty allow-list + `APP_PUBLIC_HOSTNAME` set; `iss` = that host vs another | own issuer accepted, other rejected (fail-closed behaviour described in `jwt_test.go:47-51`) | ⬜ Todo |
| 10 | `aud` as an array (`["a","b"]`) | **decide and pin** (today `aud.(string)` fails → rejected) | ⬜ Todo |
| 11 | Step-up: `ACR=2`, `Iat = now − (ttl+1)` | 403 `step_up_required` "has expired" | ⬜ Todo |
| 12 | Step-up: tenant TTL reader returns 60 s; `Iat = now − 61 s` vs `now − 59 s` | 403 / 200 | ⬜ Todo |
| 13 | Step-up: `Iat = 0` (claim missing) with `ACR=2` | **decide and pin**; today freshness is skipped when `Iat == 0` (`jwt_middleware.go:257`) | ⬜ Todo |
| 14 | Step-up challenge JWT and back-channel logout JWT presented as Bearer to `JWTAuthMiddleware`, `OptionalUserContextMiddleware` and `MultiIssuerAuthMiddleware` | 401 everywhere | ⬜ Todo |
| 15 | JTI denylisted after revoke, then presented | 401 (exists: `jwt_test.go:877`); add a middleware-level variant | 🟨 Partial |
| 16 | `ParseTokenUnverified` used on a tampered JWT | returns claims but **never** grants access (call-site test in the multi-issuer path) | ⬜ Todo |
| 17 | Fuzz `FuzzValidateToken`: random header/claims JSON, signed and unsigned | no panic; accepted ⇒ signed by the store key, `alg ∈ {RS256, PS256}`, required claims present, `iss` allow-listed, not expired | ⬜ Todo |

## Harness / tooling needed
- A clock seam: `jwtlib.WithTimeFunc` in the parser plus `platform/clock` for `RequireStepUp` (H9).
- A token builder helper that signs arbitrary headers and claims with the active key (`activeSigningKeyForTest` exists).

## Done when
- [ ] Adding `WithoutClaimsValidation()` or widening the leeway fails a test
- [ ] Deleting `jwt.go:1099-1101` or `jwt_middleware.go:257-260` fails a test
- [ ] The foreign-issuer rejection is asserted in a readable test file
- [ ] `FuzzValidateToken` runs nightly

## Related
SECURITY-TEST-MATRIX rows 1–6, 23; guard-mutation rows 8–10, 13; TST-004, TST-019, TST-027.

## Re-audit 2026-11-28
Correction and extra evidence (measured with `go test -overlay` guard deletion):
- The issuer allow-list is now readable (`internal/platform/jwt/token_type.go:192-213`) and IS guarded: disabling the check at `jwt.go:1181` fails `./internal/platform/jwt/`. Case 8/9 are therefore partly covered; keep them to pin the exact foreign-issuer and empty-allow-list behaviour.
- Also killed: access-token type check `token_type.go:68`, JTI denylist `jwt.go:1141`, RS256 pin `jwt.go:1095`.
- New gap: the DPoP binding call inside `JWTAuthMiddleware` (`jwt_middleware.go:121`) can be disabled with every test green in middleware, server, iam, idp, secpolicy, dashboard and user packages. `enforceDPoPBinding` is tested alone (`dpop_binding_test.go:38-68`) but never through the middleware. Add: a cnf.jkt-bound access JWT sent as `Bearer` without a proof to `JWTAuthMiddleware` → 401.

## Fix 2026-11-28
Tests only.
- `internal/platform/middleware/guard_callsite_test.go` `TestJWTAuthMiddleware_EnforcesDPoPBinding`: a `cnf.jkt`-bound access token presented as `Bearer`, or as `DPoP` without a proof, gets 401 from `JWTAuthMiddleware`. With a proof (validator stubbed to accept) it gets 200. This kills M27, the binding call inside `JWTAuthMiddleware`, which survived the re-audit.
- `internal/platform/jwt/jwt_time_alg_test.go`:
  - `TestValidateToken_ExpiryAndNotBefore` (cases 1–3): exp 35 s past is rejected with `ErrTokenExpired`, and exp 25 s past is accepted (pins the 30 s `tokenValidationLeeway`). nbf 35 s ahead is rejected.
  - `TestValidateToken_RejectsOtherAlgorithms` (cases 5–6): PS384 and PS512 signed with the real key are rejected ("unexpected RSA-PSS signing method"), the PS256 control is accepted, and `alg: none` is rejected. This closes guard row 8.

Left open (Partial): case 4 (malformed exp), 7 (header key injection), 9–10, 11–13 step-up freshness via `auth_time`, 14 (challenge/logout JWTs as bearer), 16–17.

## Fix 2026-11-28
`TestAuthChain_ProtectedManagementRoute` (integration) adds router-level evidence: a token with valid claims signed by another key is 401, a denylisted JTI is 401, and an unknown subject is 401. These run on the real internal router with real Redis. Unit cases 4, 7, 9–14 and 16–17 are left open.

## Fix 2026-11-28 (sweep 3)
Tests only.
- `internal/platform/jwt/jwt_edge_cases_test.go`: case 4 (exp as string, missing, null, 1e20 — all rejected; 1e20 overflows to "expired"), case 6 (`none`, `NONE`, missing alg, HS256 — unsigned and with a real RS256 signature under the wrong alg), case 7 (attacker key embedded as `jwk` with `jku`/`x5u`; ES256 refused; `jku` on a genuine token changes nothing), case 8 (foreign issuer), case 10 decided and pinned (array `aud` rejected), case 14 (step-up challenge and back-channel logout tokens refused by `ValidateAccessToken`).
- `internal/platform/middleware/step_up_ttl_test.go`: case 12 (tenant window 60 s: 59 s passes, 61 s refused; no tenant → 300 s default). Cases 11 and 13 were already pinned (stale and missing `auth_time` → 403).
- Case 17: `FuzzValidateJWT` (TST-019 case 4).

**Real bug found (not fixed): a correctly signed token with `"exp":0` never expires.** golang-jwt reads a numeric date of 0 as "unset", and `validateTokenClaims` only checks that the `exp` key exists. No mint path writes 0 today, so this is defence in depth. Pinned by the skipped subtest "exp zero is rejected (case 4)". Fix: require `GetExpirationTime()` non-nil (or `jwtlib.WithExpirationRequired()`).

Left open: case 9 (empty allow-list variants: the allow-list no longer exists, `iss` is exactly `APP_PUBLIC_HOSTNAME`, covered by case 8), case 14 for `MultiIssuerAuthMiddleware`, case 16.

## Fix 2026-12-03
Tests only. `internal/platform/middleware/multi_issuer_token_types_test.go`:
- Case 14 (the last surface): `TestMultiIssuerAuthMiddleware_RejectsNonAccessFirstPartyTokens`. The step-up challenge JWT and the back-channel logout JWT carry our issuer, so the multi-issuer middleware sends them to first-party validation: 401 under both `Bearer` and `DPoP`, the handler never runs, and the federation lookup is never reached. Overlay check: swapping `ValidateAccessTokenWithContext` for `ValidateTokenWithContext` in `multi_issuer_middleware.go` fails both.
- Case 16: `TestMultiIssuerAuthMiddleware_UnverifiedPeekNeverGrants`. `ParseTokenUnverified` happily parses a first-party token whose payload was swapped (elevated scope, original signature) and one with the signature stripped; the middleware refuses both with 401 and no claims reach the handler. The untampered token passes (baseline).
- Case 9 is obsolete: there is no issuer allow-list any more, `iss` must equal `APP_PUBLIC_HOSTNAME` (case 8 pins the foreign issuer).
The `exp: 0` bug pinned in sweep 3 has since been fixed on main (the skipped subtest is gone).
