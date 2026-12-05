# ECO-033: Both SDK verifiers accept a DPoP-bound access JWT as a plain Bearer, and the Go guards refuse the correct `DPoP` scheme

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go` (`Verify`, `Middleware`, `bearer`), `authz/guard.go` (`Bearer`, `BearerFromMetadata`); maintainerd-sdk-javascript `src/verify.ts` |
| Standard | RFC 9449 §7.1 (a DPoP-bound token MUST be presented with the `DPoP` scheme and a valid proof), §6.1 (`cnf.jkt`) |
| Found | Re-audit 2026-11-28 |

## Summary
When a client is DPoP-bound, auth mints access tokens with `cnf.jkt` and `token_type: "DPoP"`. Auth's own middleware enforces the binding: it requires the `DPoP` scheme and a valid proof. The SDK verifiers that every other resource server uses read neither `cnf` nor the `DPoP` header. A stolen DPoP-bound token therefore works at any SDK-protected API when it is sent as `Authorization: Bearer`. A well-behaved client that uses the spec-mandated `Authorization: DPoP <token>` gets 401 "missing bearer token". Sender-constraining works only on auth itself.

## Evidence
- Auth mints the binding: `maintainerd-auth/internal/platform/jwt/jwt.go:505-507`. When the request is DPoP-bound it sets `claims["cnf"] = {"jkt": …}` and `claims["token_type"] = "DPoP"`.
- Auth enforces it: `maintainerd-auth/internal/platform/middleware/dpop_binding.go:66-87` (`!strings.EqualFold(scheme, "dpop")` → `errDPoPRequired`; it also requires the `DPoP` proof header and fails closed when no validator is wired).
- The Go SDK has no `cnf` check: `maintainerd-sdk/auth/verifier.go:48-74`. Its scheme parsing accepts Bearer only: `verifier.go:138-142` (`strings.EqualFold(header[:7], "bearer ")`), and the same holds in `authz/guard.go:411-418` (`Bearer`), which `Guard.Middleware` uses at `guard.go:320`.
- The JS SDK has no `cnf` check: `maintainerd-sdk-javascript/src/verify.ts:34-65`.
- Neither SDK has DPoP proof validation code (`grep -i dpop` across both SDK sources finds 0 hits).

## Impact / failure scenario
A tenant enables `dPoPRequired` on a client to protect against token theft (for example, an SPA on another domain). An attacker who copies the access token (through XSS or a log) replays it as `Bearer` against the tenant's own APIs protected by `maintainerd-sdk` or the JS `TokenVerifier`, and it is accepted. Meanwhile, a correct client library that sends `DPoP <token>` is refused by the Go middleware and guard. To integrators, that looks like another "invalid token" for external apps.

## Root cause
The verifiers were written before auth gained sender-constrained tokens, and the binding was added only to auth's internal middleware.

## Recommended fix
Keeps all current Bearer tokens (no `cnf`) working exactly as today.
- In both verifiers, if the token carries `cnf.jkt`, require the `DPoP` scheme plus a valid RFC 9449 proof (`htm`, `htu`, `iat`, `ath`, `jti`, and a JWK thumbprint equal to `cnf.jkt`). Otherwise reject with `invalid_token`.
- Accept `Authorization: DPoP <token>` in `bearer()` / `authz.Bearer()` (and the gRPC metadata extractor), and pass the proof to the verifier.
- Minimum interim step if proof validation is deferred: refuse any token carrying `cnf` with a clear error. A refusal is safer than silently downgrading the token to a bearer.

## Acceptance criteria
- [ ] A token with `cnf.jkt` sent as `Bearer` is rejected by Go `Verifier.Middleware`, `authz.Guard.Middleware`, and JS `TokenVerifier`.
- [ ] The same token sent as `DPoP` with a matching proof is accepted. With a proof for a different key, it is rejected.
- [ ] A token without `cnf` behaves exactly as today.

## Tests to add
- Go: `auth/verifier_test.go` (new, see ECO-027) table cases for cnf+Bearer, cnf+DPoP+good proof, cnf+DPoP+wrong key, and no-cnf+Bearer.
- JS: `verify.test.ts` with the same matrix.

## Related
ECO-003, ECO-009, ECO-027. Area 01/02 (DPoP minting and binding), ECO-016 (the `DPoP` CORS header).

## Fix 2026-11-28
- Go `auth/verifier.go`: `Verify` (Bearer) refuses tokens with `cnf` (`ErrDPoPBound`). New `VerifyRequest(r)` accepts `Bearer` or `DPoP <token>`. For DPoP it validates the RFC 9449 proof: `typ dpop+jwt`, signature by the embedded JWK, RFC 7638 thumbprint == `cnf.jkt`, `htm`, `htu` (query ignored; scheme from TLS/X-Forwarded-Proto), `iat` within 5 min / 30s future (auth's window), `ath`, and in-memory `jti` replay. `Middleware` uses it. `authz.Guard.Middleware` accepts the `DPoP` scheme and passes the request to `SDKVerify`. gRPC stays Bearer-only, so a bound token there is refused.
- JS `src/verify.ts`: `verify(token, { proof, method, url })` with the same checks; a bound token without a proof is refused.
- Preserved: tokens without `cnf` behave as before.
- Tests: Go `TestVerify/DPoP-bound_token_as_plain_Bearer`, `TestMiddleware/*` (bound as Bearer, DPoP good proof, other key, other URL, no proof, replayed proof), `authz` `TestHTTPGuardAcceptsTheDPoPScheme`; JS `TokenVerifier DPoP` suite. The Go/JS cases failed before the fix.
- Known limit: the replay cache is per process.

## Follow-up 2026-12-02: shared replay cache
- Go `auth/verifier.go`: optional `Verifier.ReplayCache` (`Store(ctx, id, exp) (fresh, err)`), used instead of the per-process map when set; an error refuses the proof. Test: `TestSharedReplayCache` (two verifiers, one cache: the second use is refused).
- JS `src/verify.ts`: the same option (`replayCache`); see the JS SDK commit.
- Default unchanged: without the option the guard stays per process.
