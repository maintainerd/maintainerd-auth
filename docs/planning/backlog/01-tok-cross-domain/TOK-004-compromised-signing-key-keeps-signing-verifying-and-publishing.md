# TOK-004: Marking a signing key "compromised" (or retiring it) does not stop the process from signing with it, verifying it, or publishing it in JWKS

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code). To confirm at runtime: `POST /api/v1/oauth/signing-keys/{active kid}/compromise`, then log in and decode the new token's `kid` and `GET /.well-known/jwks.json`. Expect the compromised `kid` to still sign and still be published. |
| Mode | Both |
| Component | `internal/oauth/service_signing_key.go:141-155`, `repository_signing_key.go:49-51`, `handler_discovery.go:144-176`; `internal/platform/jwt/jwt.go` (`keyStore`) |
| Standard | NIST SP 800-57 Pt.1 §8.3 (compromise recovery), OWASP ASVS V11 (key management), OIDC Core §10.1 |

## Summary
The emergency control `MarkCompromised` only changes the DB row's `status`. The process keeps the compromised key as its active signer and verifier, and JWKS keeps publishing it because JWKS always appends the in-memory keys. Until every replica restarts, attacker-forged tokens signed with the leaked key are accepted by maintainerd and by every external resource server, and new legitimate tokens keep being signed with the leaked key. `Retire` behaves the same way.

## Evidence
1. `service_signing_key.go:141-154` updates the row only:
   ```go
   // No last-key guard here on purpose. Refusing to disown a key ...
   if err := s.repo.MarkCompromised(kid); err != nil {
   ```
   The interface doc (L36-39) promises: "stops being published and stops being usable immediately".
2. `repository_signing_key.go:49-51`: `Update("status", "compromised")`. Nothing touches `jwt.defaultKeyStore`.
3. JWKS appends memory keys unconditionally. `handler_discovery.go:161-176`: `for _, e := range jwt.GetAllPublicKeys() { … keys = append(keys, …) }`. DB status is not consulted for these.
4. Signing (`jwt.go:934-963`) and verification (`jwt.go:1092-1113`) read only the in-memory store.
5. Only a restart drops it: `ensureGlobalSigningKey` loads the newest **active** row (`startup_signing_key.go:147-169`). Other replicas are never told.

## Impact / failure scenario
An operator learns the key leaked and clicks "compromise". The attacker keeps minting `sub=<any admin>` tokens with that `kid`. maintainerd accepts them (`RequireManagementClient` and permission checks pass) and every RS using JWKS accepts them, until each replica restarts. Users are told the incident is contained while it is not.

## Root cause
Key status lives in the DB, but signing, verification and the in-memory half of JWKS never consult it. This is the same structural gap as TOK-003.

## Recommended fix
1. `MarkCompromised(kid)`:
   - if `kid` is the active signer, rotate first (new persisted key, installed);
   - evict `kid` from the verification set (`jwt.RevokeKID(kid)`);
   - add it to a shared revoked-kid set (DB status is enough if verifiers resolve keys from the DB; otherwise a Redis set) that every replica checks in `verificationKey`.
2. JWKS: publish only keys whose DB status is `active`/`next`. Use memory only as a fallback when the DB is unreachable, and even then filter out revoked kids.
3. `Retire`: same eviction from the publish set. Keep verification only while tokens can still be live.
4. Audit-log the event and surface "replicas converged" in the response.

## Acceptance criteria
- [ ] After `compromise`, the next token is signed with a different `kid` on every replica within a bounded time (≤ refresh interval).
- [ ] A token signed with the compromised `kid` is rejected by `ValidateTokenWithContext` on every replica.
- [ ] JWKS no longer contains the compromised `kid`.

## Tests to add
- Service test with the real key store: compromise the active `kid`, then the signer changes, verifying an old token fails, and JWKS excludes the `kid`.
- Handler test for JWKS filtering of in-memory keys by status.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [OAU-004](../02-oauth-oidc-flows/OAU-004-key-compromise-and-retire-not-applied-in-memory.md)
TOK-003.

## Fix 2026-11-28
`signing_keys` is now the one key set every replica shares (`internal/oauth/startup_signing_key.go`). `JWT_PRIVATE_KEY` stays required and is registered at boot as a row holding only its public key (`key_encryption_key_id='env'`, empty `private_key_encrypted`), so it can be rotated away from, retired and compromised like any key. `syncSigningKeys` installs the active rows into the process (`jwt.InstallKeySet`): the newest row with a usable private key signs, every other active row verifies. It runs at boot (`oauth.InitSigningKeys`, `cmd/server/bootstrap.go`), every minute on every replica (`StartSigningKeySync`, `cmd/server/workers.go`), right after a local rotate/retire/compromise, and (rate-limited to once per 5 s) when a token carries an unknown `kid` (`jwt.SetKeyRefresher`).
- `MarkCompromised`: marks the row, and if the key was signing rotates a fresh key in (falls back to the next active key if rotation fails), then reloads, so this replica stops signing and verifying with it at once; others within a minute.
- `Retire`: reloads after the update; also refuses to retire the key that is signing (keeps the last-key guard).
- JWKS now publishes the active DB rows only (memory only when the table cannot be read), so a disowned key leaves JWKS on every replica at once.
- Not done: no audit-log entry / "replicas converged" response (separate concern).
- Tests: `TestKeyRotationService_DisownedKeyStopsEverywhere/*`, `TestOAuthDiscoveryHandler_JWKSPublishesActiveRows`. Failed with the row-only behaviour (mutation run).
