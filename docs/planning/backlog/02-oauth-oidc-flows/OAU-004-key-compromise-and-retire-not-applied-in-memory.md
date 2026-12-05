# OAU-004: Marking a signing key compromised (or retired) only flips a DB flag; the key keeps signing, verifying and being published until every replica restarts

> 🔁 **Duplicate of [TOK-004](../01-tok-cross-domain/TOK-004-compromised-signing-key-keeps-signing-verifying-and-publishing.md)** (lead review 2026-10-15). Fix and track on TOK-004; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-004](../01-tok-cross-domain/TOK-004-compromised-signing-key-keeps-signing-verifying-and-publishing.md) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_signing_key.go`, `internal/oauth/repository_signing_key.go`, `internal/oauth/handler_discovery.go` (JWKS), `internal/platform/jwt/jwt.go` (keyStore) |
| Standard | RFC 7517 §5, NIST SP 800-57 key compromise response, OWASP ASVS 6.4 |

## Summary
`POST /api/v1/oauth/signing-keys/{kid}/compromise` is documented as "disown a leaked key now", but it only runs `UPDATE signing_keys SET status='compromised'`. The process-wide in-memory key store — which signs every token and is the only thing `ValidateTokenWithContext` verifies against — is untouched, and JWKS publishes the union of DB rows **and** in-memory keys. If the compromised kid is the active key, the server keeps signing new tokens with it; any token an attacker forges with the leaked key keeps validating; and RPs keep receiving the key in JWKS. `Retire` has the same gap ("stop publishing a key" does not stop publishing it if it is in memory).

## Evidence
`internal/oauth/service_signing_key.go:141-150` → `internal/oauth/repository_signing_key.go:49-51`:
```go
func (r *signingKeyRepository) MarkCompromised(kid string) error {
    return r.DB().Model(&SigningKey{}).Where("kid = ?", kid).Update("status", "compromised").Error
}
```
No call into `internal/platform/jwt` (no evict/rotate) on this path; `Retire` (`service_signing_key.go:124-138`, `repository_signing_key.go:42-47`) likewise.

`internal/oauth/handler_discovery.go:161-176` — JWKS appends every in-memory key regardless of DB status:
```go
for _, e := range jwt.GetAllPublicKeys() {
    if _, dup := seen[e.KID]; dup { continue }
    ...
    keys = append(keys, JWKKeyDTO{ ... Kid: e.KID, Alg: "RS256", ... })
```
`internal/platform/jwt/jwt.go:156-175` — signing and verification come only from the in-memory store; there is no deny-list of compromised kids. `internal/oauth/routes.go:195-196` advertises the semantics.

## Impact / failure scenario
Operator learns the active private key leaked and calls `/compromise` on it: (1) every replica keeps minting tokens with the leaked key; (2) attacker-forged tokens (any `sub`, any tenant via `provider_id`/`tenant_id`) keep validating on this server; (3) RPs still trust it via JWKS. The incident response control is a no-op until a full restart of all replicas — and on restart `ensureGlobalSigningKey` loads the newest *active* row, so if no rotation was done first the server generates a fresh key and all sessions drop at once.

## Root cause
Key lifecycle state lives in the DB, but signing/verification/JWKS publication are driven by a process-local cache that the lifecycle operations never update (same split as OAU-003).

## Recommended fix
- `MarkCompromised(kid)`: in one operation (a) if `kid` is the active signing key, rotate to a freshly generated persisted key first; (b) evict `kid` from the in-memory store (new `jwt.EvictKID`), and add it to a verification deny-list so `verificationKey` rejects it; (c) exclude it from JWKS (filter in-memory entries by DB status, or drop the in-memory union once OAU-003 makes DB the source of truth); (d) notify other replicas (Redis pub/sub or short-interval poll of `signing_keys`).
- `Retire(kid)`: refuse to retire the active signing key; stop publishing but keep verifying until max token TTL (or document that retire is only for keys older than the retention window).
- Emit an audit event and consider revoking all refresh tokens / sessions minted under the compromised kid (optional, documented trade-off: mass logout vs. assurance).

## Acceptance criteria
- [ ] After `/compromise` on the active kid, new tokens carry a different kid without restart.
- [ ] A token signed with the compromised kid fails `ValidateTokenWithContext` on every replica within a bounded time (e.g. ≤ 60 s).
- [ ] JWKS no longer lists the compromised kid.
- [ ] `/retire` on the active kid is refused.

## Tests to add
- Service test with the real jwt store: sign → compromise → validate fails; JWKS excludes kid; next signed token has new kid.
- Retire active kid → error.

## Related
OAU-003 (rotation evicts previous keys / no replica convergence). Area 01 (token verification), area 07 (multi-replica signalling).
