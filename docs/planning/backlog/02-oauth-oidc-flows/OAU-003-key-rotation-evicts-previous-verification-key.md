# OAU-003: Signing-key rotation drops the previous key from in-process verification and never reaches other replicas, invalidating outstanding tokens

> 🔁 **Duplicate of [TOK-003](../01-tok-cross-domain/TOK-003-key-rotation-drops-previous-key-and-never-reaches-other-replicas.md)** (lead review 2026-10-15). Fix and track on TOK-003; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-003](../01-tok-cross-domain/TOK-003-key-rotation-drops-previous-key-and-never-reaches-other-replicas.md) |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/startup_signing_key.go`, `internal/oauth/signing_key_rotation_runner.go`, `internal/platform/jwt/jwt.go` (keyStore), `internal/platform/runner/secret_refresh.go`, `cmd/server/workers.go` |
| Standard | RFC 7517 §5 / OIDC Core §10.1.1 (key rollover: old keys stay usable for verification until tokens expire) |

## Summary
`rotateGlobalSigningKey` persists a new key and then installs it with `jwt.InstallKeyFromPrivatePEM`, whose `keyStore.install` sets `retiringKeys = nil`. Token verification on this server (`ValidateTokenWithContext`) only consults the in-memory store, so immediately after every rotation every token signed with the previous key — access tokens, ID tokens used as `id_token_hint`, and first-party authn refresh JWTs — fails with "unknown key ID". Each replica runs its own ticker and never loads keys minted by other replicas, so in a multi-replica deployment tokens signed by replica A are rejected by replica B. JWKS still publishes the old/peer keys from the DB, so external RPs are fine while the auth server rejects its own tokens.

## Evidence
`internal/oauth/startup_signing_key.go:33,94`:
```go
var installSigningKey = jwtplatform.InstallKeyFromPrivatePEM
...
if err := installSigningKey(privPEM, kid); err != nil {
```
`internal/platform/jwt/jwt.go:132-139` (`install`) vs `:106-130` (`rotate`, which would keep the old key):
```go
func (ks *keyStore) install(privKey *rsa.PrivateKey, pubKey *rsa.PublicKey, kid string) {
    ...
    ks.activeKID = kid
    ks.retiringKeys = nil
}
```
`internal/platform/jwt/jwt.go:162-175` — `verificationKey` only knows the active kid and `retiringKeys`; `:1106-1112` `ValidateTokenWithContext` uses it exclusively.
`internal/oauth/startup_signing_key.go:30-33` comment admits the installer is meant to be swapped for "a rotate-preserving installer" — it never was. Tests stub `installSigningKey` (`signing_key_rotation_runner_test.go:57`, `service_signing_key_lifecycle_test.go:83`), so no test verifies an old kid still validates.
`cmd/server/workers.go:63-68` claims the runner "is safe to run on every replica … all replicas converge", but `signing_key_rotation_runner.go:64-80` rotates per process and nothing reloads `signing_keys` after boot (`EnsureGlobalSigningKeyFromDB` runs once, `cmd/server/bootstrap.go:99`).
`internal/platform/runner/secret_refresh.go:56` → `jwt.InitJWTKeys()` → `install` (`jwt.go:292`) also discards the previous env key when an operator rotates `JWT_PRIVATE_KEY`.
`internal/authn/service_refresh.go:68` — first-party refresh tokens are JWTs validated by the same store.

## Impact / failure scenario
- DB-backed key mode (no `JWT_PRIVATE_KEY`; runner default `JWT_KEY_ROTATION_PERIOD_SECONDS=86400`): once a day every logged-in user's access cookie and refresh JWT become unverifiable → mass logout; RP access tokens issued before the tick 401 at `/oauth/userinfo`, `/oauth/revoke` stops denylisting them, `id_token_hint` at end_session is ignored.
- Any mode: `POST /api/v1/oauth/signing-keys/rotate` (control plane) causes the same instant invalidation; with an env key, a restart reloads the env key and every token signed by the DB key is unverifiable.
- 2+ replicas: tokens minted by A fail on B as soon as either rotates; behind a load balancer this is random 401s.

## Root cause
Key installation is "replace", not "rotate", and verification is process-local instead of being backed by the published key set.

## Recommended fix
1. Install rotated keys with `keyStore.rotate` semantics (keep previous public keys until max token lifetime) — add `jwt.RotateInstallFromPrivatePEM` and use it in `rotateGlobalSigningKey` and `refreshJWTKeys`.
2. Make verification fall back to the persisted key set: on unknown `kid`, look up active (non-compromised) `signing_keys` rows by kid (cached, e.g. 60 s) and verify with that public key. This fixes cross-replica verification.
3. Converge signing across replicas: a single rotation per period (Postgres advisory lock / leader) and replicas periodically adopt the newest active key; follow publish-then-sign (publish new key, wait ≥ JWKS cache max-age, then start signing).
4. Fix the misleading comment in `workers.go`.

## Acceptance criteria
- [ ] After `rotateGlobalSigningKey`, a token signed by the previous kid still validates until its `exp`.
- [ ] A token signed by another replica's key (present in `signing_keys`) validates on this replica.
- [ ] `POST /signing-keys/rotate` does not log out any session.
- [ ] Env-key refresh keeps the old public key for verification for the max token TTL.

## Tests to add
- Unit: generate token → `rotateGlobalSigningKey` with the real installer → `ValidateTokenWithContext(oldToken)` succeeds.
- Unit: two key stores sharing one repo (simulated replicas) → cross-validation succeeds.
- Unit: `refreshJWTKeys` with a changed key keeps the old kid verifiable.

## Related
OAU-004 (compromise/retire do not touch the in-memory store). Area 01 (JWT validation chain), area 07 (multi-replica runtime).
