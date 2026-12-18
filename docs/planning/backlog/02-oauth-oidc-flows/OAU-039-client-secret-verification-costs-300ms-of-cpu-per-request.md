# OAU-039: Every client-secret check is a bcrypt-12 hash (~300 ms of CPU), which caps the token and introspection endpoints at a few requests per second per core

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Availability |
| Severity | Medium |
| Confidence | Confirmed — measured on the CI stack (TST-026, Fix 2026-12-07) |
| Mode | Both |
| Component | `internal/platform/security/hash.go` (`HashClientSecret`, `CompareClientSecret`), `internal/oauth/authentication.go:489` (`clientSecretMatches`) |
| Standard | RFC 6749 §2.3.1; NIST SP 800-63B §5.1.1.2 (slow KDFs are for low-entropy memorized secrets); OWASP Password Storage Cheat Sheet |
| Found | Nightly load smoke, 2026-12-07 |

## Summary
Client secrets are 256-bit random strings the server generates, yet they are stored and verified like user passwords: `bcrypt(sha256(secret), cost 12)`. Every `client_secret_basic`/`client_secret_post` request to `/oauth/token`, `/oauth/introspect` and `/oauth/revoke` therefore spends ~300 ms of CPU before it does any work. A slow KDF protects low-entropy secrets against offline guessing; a 256-bit secret is not guessable, so the cost buys nothing and caps throughput.

## Evidence
CI stack (`tests/load/stack`, release image, 4 vCPU), `tests/load/oauth_load.js` and `oauth_code_introspect_load.js`, 2026-12-07:
- one sequential client_credentials request: 0.30–0.33 s every time (curl, 12 requests);
- smoke at 5 rps: client_credentials p95 329 ms (min 300 ms), introspect p95 364 ms (min 300 ms); userinfo, which checks no secret, p95 11 ms;
- at 20 rps the endpoint saturates: p95 1.84 s.
The TST-026 case 1 target (500 rps, p95 < 150 ms) and case 5 (introspect p95 < 50 ms) cannot be met on any hardware while each request costs 300 ms of CPU. It is also a CPU-amplification lever: the per-IP failure budget (10/min) bounds one source, not a distributed one.

## Root cause
`HashClientSecret` reuses the password scheme (`BcryptCost = 12`), and `CompareClientSecret` runs it on every authentication.

## Recommended fix
Industry practice for server-generated, high-entropy client secrets is a fast keyed or unkeyed hash with a constant-time compare (Keycloak stores client secrets encrypted and compares directly; Ory Hydra offers PBKDF2 or SHA-based hashers for this reason):
- store `HMAC-SHA-256(HMAC_SECRET_KEY, secret)` (or SHA-256) for new and rotated secrets, compared with `subtle.ConstantTimeCompare`;
- keep verifying existing bcrypt hashes, and rehash to the new format on the next successful authentication;
- keep the previous-secret grace path (`PreviousSecretHash`).
Preserved behaviour: secrets shown once, never logged, constant-time comparison, rotation grace window.

## Acceptance criteria
- [x] A client_credentials request spends < 5 ms in secret verification.
- [x] Existing bcrypt-hashed secrets still authenticate and are migrated on success.
- [x] The smoke bounds in `oauth_load.js` / `oauth_code_introspect_load.js` (600 ms) are tightened to the full targets.

## Tests to add
- `internal/platform/security/hash_test.go`: new-format round trip, legacy bcrypt verify, wrong secret, constant-time path.
- `internal/oauth/authentication_test.go`: bcrypt hash rehashed after a successful authentication.

## Related
TST-026 (cases 1, 5), OAU-008 (token endpoint rate limits), OAU-040.

## Fix 2026-12-18

- **Decision: cache a successful verification, keep bcrypt at rest.** The ticket's recommendation (store a fast HMAC or SHA-256 for new secrets) was weighed against the owner's rule for this change, which is never to weaken storage: a database leak must still face a slow, salted hash. The verified-secret cache gives the same throughput without that trade, and needs no migration and no rehash-on-use path. Storage, `HashClientSecret`, the previous-secret grace window and the "shown once, never logged" rules are unchanged.
- **Code.** `internal/platform/security/client_secret_cache.go` and `CompareClientSecret` (`hash.go`), the one root every client-secret check goes through (OAuth `clientSecretMatches` and the federation token exchange). After a slow verification **succeeds**, it keeps `HMAC-SHA-256(k, stored hash ‖ 0 ‖ secret)` under the stored hash, where `k` is 32 random bytes made at process start that never leave memory. The next check of that hash recomputes the MAC and compares it with `hmac.Equal` (constant time). A missing, expired or non-matching entry runs bcrypt exactly as before, so a wrong secret is never cached and always pays the full cost. Bounds: 5 min per entry and 10,000 entries per process (a full map is dropped whole).
- **Why it cannot serve a stale secret.** The key is the stored bcrypt hash, which is unique per client and secret (random salt). Rotation writes a new hash, so a cached old secret can never verify against the new one. The grace window, revocation and client status are all decided on the client row the caller reads from the database on every request (`findActiveClientByIdentifier` filters `status = active`; the previous hash is compared only while `previous_secret_expires_at` is in the future) before the cache is reached. That holds on every replica, with no invalidation message to lose.
- **Acceptance.** Criterion 1: `BenchmarkCompareClientSecret`, a correct secret, 284 ms/op before and 1.9 µs/op after (4 vCPU). A client's first check on each replica, and the first after an entry expires, still costs one bcrypt. Criterion 2: no stored format changes, so existing bcrypt hashes verify unchanged and there is nothing to migrate. Criterion 3: the smoke bounds are back at the full targets: client_credentials p95 < 150 ms (`oauth_load.js`), introspect p95 < 50 ms (`oauth_code_introspect_load.js`); `docs/operations/load-testing.md` updated.
- **Tests.** `TestCompareClientSecret_VerifiedCache` (a hit costs no bcrypt and holds a MAC, not the secret; a wrong secret writes nothing and is refused beside a cached right one; rotation; expiry; size bound; a per-process key; KDF-envelope hashes), `TestClientSecretMatches_VerifiedSecretCacheFollowsTheRow` (rotation with grace, grace over while cached, revoked), `TestAuthenticateOAuthClient_DisabledClientIsRefusedWithAWarmSecret` (a disabled or deleted client is refused on the next request although its secret is cached), `BenchmarkCompareClientSecret`.
- **Left open.** The cache is per replica (`shortcut:` comment in the code). The k6 bounds were not run on the CI stack in this change; the nightly load smoke runs them.
