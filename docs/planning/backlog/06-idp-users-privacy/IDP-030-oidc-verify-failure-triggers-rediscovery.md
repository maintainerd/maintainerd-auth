# IDP-030: Every failed upstream ID-token verification evicts the cached OIDC provider and re-runs discovery — unauthenticated callers can drive unbounded outbound fetches

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`validateOIDCToken`, `getOrDiscoverProvider`) |
| Standard | OWASP ASVS V11 (business-logic anti-automation); RFC 7517 / OIDC Core §10.1.1 (key rollover — refetch JWKS on unknown `kid`, rate-limited) |

## Summary
`validateOIDCToken` treats *any* verification error — expired token, wrong audience, garbage signature — as a possible key rotation: it deletes the cached `*oidc.Provider`, performs a fresh discovery fetch (with the slash-variant retry, so up to two requests) and verifies again, which in turn fetches the JWKS. `/federation/token` and Mode B are unauthenticated, so each junk request with a valid `provider_identifier`/issuer costs 2–3 outbound HTTPS calls with a 30 s timeout, and concurrent requests stampede (each one deletes and repopulates the shared cache entry).

## Evidence
`internal/idp/service_federation.go:1355-1364`
```go
idToken, verr := verifier.Verify(ctx, rawToken)
if verr != nil {
	s.providerCache.Delete(issuer)
	provider, err = s.getOrDiscoverProvider(octx, issuer)
	...
	verifier = provider.Verifier(verifierCfg)
	idToken, verr = verifier.Verify(ctx, rawToken)
}
```
`newOIDCProviderTolerant` (`:1433-1453`) may issue a second discovery for the alternate slash form; `go-oidc`'s `RemoteKeySet` already refetches the JWKS on an unknown `kid`, so the eviction adds no key-rotation coverage.

## Impact / failure scenario
Request amplification against upstream IdPs (possible upstream rate-limiting/ban of the deployment's egress IP → federation outage for all tenants using that IdP), goroutines blocked up to 30 s per request, and latency spikes. Bounded only by the global 100 req/min/IP limiter (federation is outside the credential limiter, IDP-011).

## Root cause
Cache invalidation keyed on "verification failed" rather than on "signing key not found".

## Recommended fix
Remove the evict-and-rediscover retry (go-oidc already handles unknown `kid`), or restrict it to `errors.As(verr, *oidc.…)` "failed to verify signature: … no matching key" cases and rate-limit rediscovery per issuer (e.g. at most once per minute, singleflight). Give provider entries a TTL (e.g. 24 h) so discovery metadata changes are eventually picked up.

## Acceptance criteria
- [ ] An expired / wrong-audience / malformed token causes zero outbound requests when the provider is cached.
- [ ] Rediscovery for an issuer happens at most once per configured interval, regardless of concurrency.

## Tests to add
- `service_federation_test.go`: stub `newOIDCProviderTolerant` counter; 100 invalid tokens → ≤1 discovery.

## Related
- IDP-011 (endpoint outside the credential rate limit).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `validateOIDCToken` no longer evicts the cached provider and rediscovers on a failed verification; go-oidc's key set already refetches the JWKS on an unknown `kid`. Cached providers carry a 24 h TTL so discovery changes are picked up.
**Test** (fails without the fix): `TestFederationService_ValidateOIDCToken/bad_tokens_never_re-run_discovery` (10 bad tokens, 1 discovery).
