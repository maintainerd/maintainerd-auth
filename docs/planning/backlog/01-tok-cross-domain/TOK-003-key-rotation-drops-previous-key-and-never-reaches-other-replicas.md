# TOK-003: DB-backed key rotation drops the previous key from the in-memory verifier and never reaches other replicas, so tokens signed before a rotation (or by another replica) are rejected

> ⚖️ **Lead review correction** (lead review 2026-10-15): Severity lowered from Critical: `JWT_PRIVATE_KEY` is mandatory (`internal/platform/config/config.go:224` uses `loadSecret`, so boot fails without it), so the automatic DB-backed rotation runner never starts (`cmd/server/workers.go:65`). The bug is still reachable through the manual `POST /api/v1/oauth/signing-keys/rotate` action and becomes the default path once PLT-017 is fixed — fix both together.

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code). To confirm at runtime: with `JWT_PRIVATE_KEY` unset, obtain a session, then call `POST /api/v1/oauth/signing-keys/rotate` (or wait `JWT_KEY_ROTATION_PERIOD_SECONDS`). Expect any JWT-protected call with the old token to return 401 `unknown key ID`. With 2 replicas: after replica A's tick, a token minted on A gets 401 on B. |
| Mode | Both (default self-host path: `JWT_PRIVATE_KEY` unset) |
| Component | `internal/platform/jwt/jwt.go` (`keyStore.install`, `verificationKey`, `InstallKeyFromPrivatePEM`); `internal/oauth/startup_signing_key.go`, `signing_key_rotation_runner.go`; `cmd/server/workers.go` |
| Standard | OIDC Core §10.1 (signing key rotation: keep verifying superseded keys), RFC 7517; NIST SP 800-57 key transition |

## Summary
On the DB-backed key path (the default), every rotation installs the new key with `keyStore.install`, which discards every previous verification key. From that moment this process rejects every token signed with the old `kid`: access tokens, ID tokens used as `id_token_hint`, and first-party JWT refresh tokens. At boot only the newest DB row is loaded, and a replica never loads keys another replica created. JWKS publishes the union from the DB, so **external** relying parties keep working, but maintainerd's **own** middleware does not. In practice every console/identity session is logged out once per rotation period (24h default), and a multi-replica deployment rejects roughly half its requests after the first rotation tick.

## Evidence
1. `install` wipes the verification set. `jwt.go:132-139`:
   ```go
   func (ks *keyStore) install(privKey *rsa.PrivateKey, pubKey *rsa.PublicKey, kid string) {
       ...
       ks.activeKID = kid
       ks.retiringKeys = nil
   }
   ```
2. Verification knows only the active and retiring keys. `jwt.go:162-175` returns `unknown key ID` otherwise. `ValidateTokenWithContext` uses only this store (`jwt.go:1106-1112`).
3. Rotation installs through the wiping installer. `startup_signing_key.go:33`: `var installSigningKey = jwtplatform.InstallKeyFromPrivatePEM`. Its comment says a "rotate-preserving installer" can be swapped in, but no non-test code does so. `rotateGlobalSigningKey` calls it at `:94`.
4. Boot loads only `keys[0]` (`startup_signing_key.go:153, 169`). Older rows that are still `active` and still published in JWKS are not loaded for verification.
5. Every replica runs its own runner (`cmd/server/workers.go:63-70`). Its comment claims "all replicas converge on the same active key", but each tick inserts its own row (`startup_signing_key.go:78-79`) and installs it locally only. No code path ever reloads keys written by another replica.
6. JWKS (`handler_discovery.go:144-176`) unions DB rows with memory, which masks the problem for external RPs.
7. First-party refresh verifies the JWT with this store (`authn/service_refresh.go:68`), so cookie sessions die at rotation.
8. Tests stub `installSigningKey` (`signing_key_rotation_runner_test.go:56-74`, `service_signing_key_lifecycle_test.go:81-144`). No test validates a pre-rotation token after a rotation. `docs/features/cryptography-and-keys.md:125` claims "Rotation never orphans tokens".

## Impact / failure scenario
- Single replica: at T+24h every live access token (15 min), every ID token (`id_token_hint` for logout) and every authn refresh token (7 days) fails with 401, so all console and identity users are logged out daily. OAuth opaque refresh tokens survive because they are DB lookups.
- N replicas: each replica rotates independently (N rows/day). A token minted on A is "unknown key ID" on B until both restart. Requests flap between 200 and 401 behind the load balancer.
- Secondary: JWKS is served `Cache-Control: public, max-age=3600` (`shared/constants.go:114`) and a new key signs immediately with no pre-publication. Resource servers behind a caching proxy can fail on fresh tokens for up to an hour.

## Root cause
The verifier's key set lives in process memory, seeded from a single key, while the DB is the source of truth only for publishing. Rotation therefore replaces the verifier's keys instead of adding to them.

## Recommended fix
1. In `internal/platform/jwt`, keep `kid → *rsa.PublicKey` for every **active** DB row. Add `InstallRotatedKey(privPEM, kid)` with `keyStore.rotate` semantics (promote the old active key to verification-only), and use it in `rotateGlobalSigningKey`.
2. At boot, load the public keys of all `active` rows into the verification set, not just `keys[0]`.
3. Cross-replica: on an unknown `kid`, look it up via `SigningKeyRepository.FindByKID`, require status `active`, cache it, and negative-cache misses. Also refresh the signing key periodically (or on miss) so every replica signs with the newest row.
4. Make rotation single-writer: take a Postgres advisory lock, and skip if the newest row is younger than the period, so N replicas don't create N keys.
5. Pre-publish the next key (status `next`, published in JWKS, not signing) for at least the JWKS `max-age` before activation.

## Acceptance criteria
- [ ] A token signed before a rotation validates on the rotating replica until it expires.
- [ ] A token signed by replica A validates on replica B without a restart.
- [ ] With N replicas, one rotation period produces exactly one new key row.
- [ ] After restart, every token signed by any still-active row validates.
- [ ] The docs claim "Rotation never orphans tokens" is true.

## Tests to add
- `jwt` package: sign with K1, rotate-install K2, then a K1 token validates and a K2 token validates.
- `oauth` lifecycle test using the **real** installer (not stubbed): rotate, then validate a pre-rotation token.
- Two key stores sharing one repo: a key minted by store A is resolved by store B on an unknown `kid`.
- Runner concurrency test: two runners on one DB produce one row per tick.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [OAU-003](../02-oauth-oidc-flows/OAU-003-key-rotation-evicts-previous-verification-key.md)
TOK-004 (compromise does not evict). See 07-platform-infra (HA/replicas) and 03-sessions (refresh survives rotation).

## Re-audit 2026-11-28
Confirmed again (`internal/platform/jwt/jwt.go:132-139`, `:162-175`; `internal/oauth/startup_signing_key.go:94`; `internal/oauth/service_signing_key.go:106-121`). Lead correction holds: `JWT_PRIVATE_KEY` is loaded with `loadSecret` (`internal/platform/config/config.go:224-229`), so the runner is off and the manual rotate is the trigger. Two extra effects of that manual path:
- With the env key active, a manual rotate installs a DB key through `keyStore.install`, so the env key leaves the in-memory store and therefore also leaves JWKS (JWKS adds only in-memory keys on top of DB rows, `internal/oauth/handler_discovery.go:160-175`; the env key has no DB row). Tokens signed with the env key are then rejected by maintainerd **and** by external JWKS verifiers. After a restart `InitJWTKeys` reinstalls the env key (`cmd/server/bootstrap.go:59-65`) and the DB key's tokens fail instead.
- `revokeAccessToken` returns success when validation fails (`internal/oauth/service_token.go:721-729`), so after a rotation `/oauth/revoke` answers 200 for an old-key token and denylists nothing.
The dev stack sets `JWT_PRIVATE_KEY`, so this does not show up in dev. See also TOK-021 (rotation can unpublish the key that was signing).

## Fix 2026-11-28
`signing_keys` is now the one key set every replica shares (`internal/oauth/startup_signing_key.go`). `JWT_PRIVATE_KEY` stays required and is registered at boot as a row holding only its public key (`key_encryption_key_id='env'`, empty `private_key_encrypted`), so it can be rotated away from, retired and compromised like any key. `syncSigningKeys` installs the active rows into the process (`jwt.InstallKeySet`): the newest row with a usable private key signs, every other active row verifies. It runs at boot (`oauth.InitSigningKeys`, `cmd/server/bootstrap.go`), every minute on every replica (`StartSigningKeySync`, `cmd/server/workers.go`), right after a local rotate/retire/compromise, and (rate-limited to once per 5 s) when a token carries an unknown `kid` (`jwt.SetKeyRefresher`).
- Rotation no longer drops previous keys: `rotateGlobalSigningKey` persists the row, then reloads the set (`installSigningKey`/`InstallKeyFromPrivatePEM` are gone).
- Restart loads every active row, not just `keys[0]`; the env key no longer wins back signing after a manual rotate, and it stays in JWKS because it has a row.
- A replica resolves a key minted by another replica on the first unknown `kid`, and signs with the newest key within a minute.
- `/oauth/revoke` (in `service_token.go`, not touched): pre-rotation tokens now validate, so revocation denylists them instead of answering 200 for a token it could not read.
- Preserved: persist-before-install, `kid`-less tokens verify with the signer, the JWKS cache header.
- Not done: no automatic rotation exists any more (PLT-017), so the runner single-writer criterion is moot; no `next`-key pre-publication (JWKS `max-age=3600` still applies to new keys).
- Tests (`internal/oauth/service_signing_key_lifecycle_test.go`): `TestRotateGlobalSigningKey/a_token_signed_before_the_rotation_still_validates_(TOK-003)`, `TestSigningKeySet_SharedAcrossReplicasAndRestarts/*` (restart, other replica, env-key registration, `JWT_KEY_ID` reuse). Failed with the old installer behaviour (mutation run).
