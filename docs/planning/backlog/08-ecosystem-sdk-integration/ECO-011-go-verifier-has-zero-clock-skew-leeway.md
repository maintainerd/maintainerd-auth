# ECO-011: The Go SDK verifier (used by core, secret, and agent) has zero clock-skew leeway while auth stamps `nbf = iat = now`, so fresh tokens are rejected as "invalid token" whenever the resource server's clock lags

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (re-audit 2026-11-28): traced into the library source. golang-jwt v5.3.1 `validator.go:119` always checks `nbf`, and `:217-227` compares it with leeway 0 unless `WithLeeway` is set. The SDK sets none (`auth/verifier.go:49-56`). Original runtime check still applies: skew a resource server clock 2s behind auth, then call immediately after minting; expect 401 "token is not valid yet". |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go`; consumers maintainerd `cmd/server/bootstrap.go`, maintainerd-agent `cmd/agentd/bootstrap.go`, maintainerd-secret (via `authz.Resolve`) |
| Standard | RFC 7519 §4.1.4/§4.1.5 ("MAY provide for some small leeway"); RFC 9068 §4 |

## Summary
Every access token auth mints has `nbf` equal to the issuing second. `golang-jwt/v5` validates `nbf` and `exp` with zero leeway unless `jwt.WithLeeway` is passed, and the SDK never passes it. Any resource server whose clock is even one second behind auth's rejects a token for the first seconds of its life. SPAs call their API immediately after login, which is exactly that window. Auth itself validates with a 30s leeway, and the JS SDK uses 60s, so only the Go path (core, secret, agent, and every Go integrator) has this cliff. The guard returns a generic `invalid token`, which matches the owner's symptom.

## Evidence
`maintainerd-auth/internal/platform/jwt/jwt.go:490-493`:
```go
"iat": jwtlib.NewNumericDate(now),
"exp": jwtlib.NewNumericDate(now.Add(ttl)),
"nbf": jwtlib.NewNumericDate(now),
```
Auth's own leeway: `jwt.go:51` `const tokenValidationLeeway = 30 * time.Second`, applied at `:1089-1091`.

`maintainerd-sdk/auth/verifier.go:49-56`. No `jwt.WithLeeway`:
```go
opts := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256", "ES256"})}
if v.issuer != "" { opts = append(opts, jwt.WithIssuer(v.issuer)) }
if v.audience != "" { opts = append(opts, jwt.WithAudience(v.audience)) }
parsed, err := jwt.Parse(token, v.jwks.Keyfunc, opts...)
```
JS SDK default: `maintainerd-sdk-javascript/src/verify.ts:53`, `const leeway = this.cfg.leewaySeconds ?? 60`.

Core's guard hides the cause: `maintainerd/internal/platform/authz/authz.go:339-344` returns a generic "invalid token" on any verify error.

## Impact / failure scenario
Intermittent 401s right after login or token refresh in containerised deployments with ordinary NTP drift (hundreds of ms to seconds), especially across hosts or clouds. The failures self-heal after a few seconds and are hard to diagnose.

## Root cause
The SDK relies on library defaults; the leeway decision made in auth (30s) and the JS SDK (60s) was never mirrored.

## Recommended fix
- Add `jwt.WithLeeway(30*time.Second)` by default (configurable via an option), plus `jwt.WithExpirationRequired()`.
- Optionally stop stamping `nbf` (it is optional and adds nothing when it equals `iat`). That is an area 01 decision.
- Log the specific verification failure reason at debug level in core and the SDK middleware, never in the response.

## Acceptance criteria
- [ ] A token with `nbf = now + 5s` verifies in the Go SDK; one with `nbf = now + 120s` does not.
- [ ] Leeway is configurable and documented.

## Tests to add
- `auth/verifier_test.go` (there is currently no test file for the verifier): nbf/exp at ±leeway boundaries.

## Related
ECO-003, ECO-012, ECO-027.

## Fix 2026-11-28
- Go `auth/verifier.go`: `jwt.WithLeeway(v.Leeway)`, with `Verifier.Leeway` defaulting to `DefaultLeeway` (30s, the same as auth). It is configurable and documented in the README.
- Tests: `TestVerify/nbf_5s_ahead,_inside_leeway` (failed before: "token is not valid yet") and `/nbf_120s_ahead` (still rejected).
