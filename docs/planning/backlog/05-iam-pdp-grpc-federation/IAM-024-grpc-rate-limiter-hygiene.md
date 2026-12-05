# IAM-024: The gRPC rate limiter is per-process, never evicts entries, and does not throttle failed authentication

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/grpc_interceptors.go` |
| Standard | OWASP ASVS 4.0.3 V11.1.4 / V2.2.1 (anti-automation); OWASP API4:2023 |

## Summary
The limiter is an in-memory map keyed by principal (`svc:`/`client:`/`sub:`). It applies 600 requests/min per principal, per replica, and separately for the unary and stream chains. It is consulted only **after** a token verifies, so invalid or garbage bearer tokens (each costing an RSA/PSS verification) are never throttled. Bucket entries are never removed, so the map grows with every distinct subject that ever calls (user tokens reach the limiter before the `svc` check). The bootstrap path shares one global key, so a guessing client can also starve legitimate setup calls.

## Evidence
`internal/server/grpc_interceptors.go:79-94` (no eviction), `:96-117` (a new limiter per chain)
```go
func grpcUnaryInterceptors(application *Application) []grpc.UnaryServerInterceptor {
    limiter := newGRPCLimiter(defaultGRPCRateLimit, defaultGRPCWindow)
...
func grpcStreamInterceptors(application *Application) []grpc.StreamServerInterceptor {
    limiter := newGRPCLimiter(defaultGRPCRateLimit, defaultGRPCWindow)
```
Verification happens before any limiting (`:242-245` → `:519-522` returns `Unauthenticated` with no budget charge). The limit is applied at `:266-268`, before the `svc` check at `:270-272`, so `sub:` keys from user tokens accumulate. Bootstrap uses the fixed key `"setup-bootstrap"` (`:452`).

## Impact / failure scenario
A CPU-bound DoS by flooding forged tokens. Slow memory growth on long-lived replicas. Limits multiply by replica count, so they are not a real bound. An attacker spamming bad bootstrap tokens exhausts the shared budget during a first-boot window.

## Root cause
A simple fixed-window limiter was placed after authentication, and there is no shared store.

## Recommended fix
- Add a per-peer-IP (or per-cert CN) pre-auth limiter in front of token verification.
- Use the existing Redis-backed limiter (the REST side has one) for cross-replica limits. Otherwise add TTL eviction (sweep entries older than the window).
- Move the principal limit after the `svc` check. Key bootstrap attempts per peer.

## Acceptance criteria
- [ ] Invalid-token floods are throttled per peer.
- [ ] Limiter memory is bounded.
- [ ] Limits are consistent across replicas (or documented as per replica).

## Tests to add
- `grpc_interceptors_test.go`: N invalid tokens from one peer → `ResourceExhausted`. Stale buckets are evicted after the window.

## Related
Area 07 (platform rate limiting).

## Fix 2026-11-28
Commit a0287dc9. In `internal/server/grpc_interceptors.go`: failed authentication is budgeted per peer IP (`authfail:<ip>`), checked before the signature verification and charged on failure. Expired buckets are swept once per window. One limiter is shared by the unary and stream chains (built in `grpcServerOptions`). The principal limit runs after the `svc` check, so user tokens no longer create buckets. Bootstrap attempts are keyed per peer. Limits are per replica (documented on `grpcLimiter`). No Redis tier was added.
- Tests: `TestGRPCLimiter_EvictsStaleBuckets`, `TestGRPCAuth_InvalidTokensThrottledPerPeer`. Both fail on the old code (overlay).
