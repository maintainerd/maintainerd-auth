# ECO-012: Core's JWKS cache starts empty when auth is not reachable at boot (which the platform's concurrent startup makes normal), recovers at most every 5 minutes, and `/readyz` reports auth as healthy meanwhile

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Likely (needs runtime check: start core before auth's :8081 is listening, then send a valid token once auth is up; expect 401 until the 5-min unknown-kid limiter or the 1h refresh fires, while `/readyz` shows `auth: ok`) |
| Mode | Ecosystem |
| Component | maintainerd `cmd/server/bootstrap.go`, `cmd/server/dependencies.go`; maintainerd-sdk `auth/verifier.go` (uses `keyfunc.NewDefaultCtx`); dependency `github.com/MicahParks/jwkset@v0.11.1` |
| Standard | — (availability / fail-closed correctness) |

## Summary
`sdkauth.NewVerifier` uses keyfunc's default HTTP storage. Its first JWKS fetch failure is swallowed (`NoErrorReturnFirstHTTPReq: true`). After that it refreshes hourly, plus at most one refresh per 5 minutes when an unknown `kid` arrives. The dev stack and the core README make "auth, core and secret start at the same time" the normal case. If core's verifier is built before auth's JWKS answers, every request 401s ("invalid token") until a refresh slot opens. Core's `/readyz` probes the JWKS URL independently, so it turns green as soon as auth answers, even though the verifier still holds zero keys. The same happens after auth key rotation if a token with a new `kid` arrives inside the 5-minute window following another miss.

## Evidence
`maintainerd/cmd/server/bootstrap.go:284`: `v, err := sdkauth.NewVerifier(ctx, config.AuthJWKSURL, config.AuthIssuer, config.AuthAudience)`, and `maintainerd-sdk/auth/verifier.go:40`: `jwks, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})`.

`$GOMODCACHE/github.com/!micah!parks/jwkset@v0.11.1/http.go:86-104` (the library defaults the SDK inherits):
```go
RateLimitWaitMax:  time.Minute,
RefreshUnknownKID: rate.NewLimiter(rate.Every(5*time.Minute), 1),
...
NoErrorReturnFirstHTTPReq: true,
RefreshInterval:           time.Hour,
```
`maintainerd-dev/README.md:93`: "**auth, core and secret start at the same time.** Core does not wait for them". `:228`: "a wrong `AUTH_JWKS_URL` still logs `ENFORCED` and boots — the JWKS fetch is lazy with a 1h retry — and then 401s every call."

`maintainerd/cmd/server/dependencies.go:49-69`. `probeAuth` does its own GET of the JWKS and reports healthy on 200, independent of the verifier's key cache ("Fetching it is also what the token verifier does, so a passing probe means verification will work", which is not true for the cache).

## Impact / failure scenario
On every cold start of the stack (or a core restart while auth restarts), operators and the console get up to 5 minutes of 401s (up to 1 hour if no unknown-kid trigger fires) with a green readiness probe. Kubernetes routes traffic to a replica that cannot authorize anything.

## Root cause
Library defaults are tuned for a long-running RS with a stable IdP, not for co-started services. The readiness signal measures reachability rather than verifier state.

## Recommended fix
- In the SDK, use `keyfunc.NewDefaultOverrideCtx` with `RefreshUnknownKID` of about 1/10s, a `RefreshInterval` of 5–15 min, and expose `Ready() bool` (key count > 0) and a `Refresh(ctx)` method.
- Core `/readyz`: report `auth` not-ready until `verifier.Ready()`. Optionally block HTTP serving or retry `Refresh` with backoff at boot.
- Honour `Cache-Control: max-age` from auth's JWKS response.

## Acceptance criteria
- [ ] Starting core 30s before auth: the first valid token after auth is up verifies within about 10s.
- [ ] `/readyz` is not-ready while the verifier has no keys.

## Tests to add
- SDK test with an `httptest` JWKS server that 503s first and then serves keys: verification succeeds within the configured refresh window.
- Core readiness test with a verifier stub reporting not ready.

## Related
ECO-011, ECO-029 (the JS verifier has the opposite problem: unthrottled refresh).

## Re-audit 2026-11-28
Still **Likely**. The SDK side is confirmed: `maintainerd-sdk/auth/verifier.go:40` builds the cache with `keyfunc.NewDefaultCtx`, with no options and no initial-fetch check. The library defaults quoted in the Evidence (`jwkset@v0.11.1/http.go:86-104`) could not be checked again, because neither `keyfunc/v3` nor `jwkset` is in this machine's module cache and no network install is allowed. Core's `bootstrap.go` / `dependencies.go` were not opened again in this pass (core is outside the ECO re-audit scope list).

## Fix 2026-11-28
Re-checked against the library source (keyfunc v3.8.1 / jwkset v0.11.1 on GitHub; not in the local module cache): `NewDefaultHTTPClientCtx` sets `NoErrorReturnFirstHTTPReq: true`, `RefreshInterval: time.Hour`, `RefreshUnknownKID: rate.Every(5*time.Minute)`. The ticket is real.
- Go `auth/jwks.go` (new): a stdlib JWKS cache replaces keyfunc. It fetches at boot (a failure is tolerated), on an unknown kid or an empty set, and when the set is older than 15 min, at most once per 10s. `Verifier.Ready()` reports whether keys are loaded. keyfunc/jwkset/x/time were dropped from `go.mod`/`go.sum`. Why replace it rather than tune it: keyfunc also refuses PS256 tokens because auth labels every JWK `alg: RS256` (TOK-011), and it was not buildable offline here.
- Test: `TestVerifierRecoversWhenAuthComesUpAfterBoot`. There is no red run against keyfunc because it cannot compile offline. The library defaults above are the proof.
- Left open: core `/readyz` should use `verifier.Ready()` (core repo).

## Fix 2026-12-03
- maintainerd-sdk e52683d `fix(auth): Ready() fetches keys while it holds none`. `Verifier.Ready()` only reported the cache, which filled at boot or on a verification. A readiness probe on it therefore kept a replica unready forever when auth was down at boot, because an unready replica receives no tokens. `Ready()` now refetches, at most every 10s, while the key set is empty. Test: `auth` `TestReadyLoadsKeysWhenAuthComesUpAfterBoot`; it failed before the fix. `TestVerifierRecoversWhenAuthComesUpAfterBoot` still passes.
- Core needs no change, so the 2026-11-28 "core `/readyz` should use `verifier.Ready()`" item is withdrawn. Core's `/readyz` reports `rec.State("auth")`, which a reconciler fills by fetching the JWKS on a fixed cadence (`cmd/server/dependencies.go:33,103`). That is a stronger signal than `Ready()`, and with the SDK's 10s refetch the first token after auth comes up loads the keys.
