# PLT-018: At-rest encryption has no AAD/row binding, uses the raw env string as a single all-purpose AES key, and silently treats undecryptable untagged values as plaintext

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/crypto/encrypt.go`, `internal/platform/config/config.go`, `internal/app/webhook_delivery.go` |
| Standard | OWASP ASVS V6.2.x (approved algorithms, key management), NIST SP 800-38D (GCM AAD), NIST SP 800-108 (KDF); CWE-323, CWE-1240 |

## Summary
AES-256-GCM with random 96-bit nonces and a key-ID envelope is a solid base. Three gaps remain:
1. `gcm.Seal`/`Open` are called with `nil` additional data, so a ciphertext is not bound to its table, column, row or tenant. Anyone with DB write access can move one tenant's encrypted SMTP password, IdP client secret, TOTP seed or webhook secret into another row and the app will accept it.
2. `APP_ENCRYPTION_KEY` must be exactly 32 **bytes of the env string**, used directly with no KDF. A 32-character ASCII or hex value carries ≤128-192 bits of entropy, and the same key serves every purpose (secrets, TOTP seeds, DB-stored signing keys).
3. `SafeDecryptAtRest` returns the stored value as plaintext when an *untagged* value fails to decrypt. In a pre-release, never-deployed system (per the migration policy) no legacy plaintext rows exist, so this branch only lets a DB-level writer plant chosen secrets. When a *tagged* value fails, it returns `""`, and the webhook path then signs with an empty HMAC key and still delivers.

## Evidence
`internal/platform/crypto/encrypt.go:38` and `:60`:
```go
result := gcm.Seal(nonce, nonce, plaintext, nil) // #nosec G407 -- random nonce prepended to ciphertext
...
result, err := gcm.Open(nil, nonce, ciphertextOnly, nil)
```
`encrypt.go:93-95` (`appEncryptionKey()` returns `config.AppEncryptionKey` as is). `config.go:237-243` checks only `len == 32`. `normalizeSecret` supports `base64:`, but this is optional and not the documented format.
`encrypt.go:200-215`:
```go
if IsEncryptedAtRest(value) {
    slog.Error("failed to decrypt a value encrypted at rest; "+ ...)
    return ""
}
// Untagged and undecryptable: legacy plaintext.
return value
```
`internal/app/webhook_delivery.go:153-154`: `secret := crypto.SafeDecryptAtRest(ep.SecretEncrypted)`, then `computeWebhookSignature(secret, …)` with no empty check.

## Impact / failure scenario
Ciphertext swapping or planting by a DB-level actor (SQL injection elsewhere, a backup restore by a semi-trusted operator, a compromised DBA account) yields cross-tenant credential reuse or attacker-chosen TOTP seeds without knowing the key. Weak operator-chosen keys reduce brute-force margin. Webhook receivers get payloads signed with an empty key, which they will reject; this fails safe but is confusing.

## Root cause
The envelope was designed for key rotation, not context binding. Key material is taken as a raw env string.

## Recommended fix
- Pass AAD = `"<table>.<column>:<tenant_id>:<row_uuid>"` (or at least table.column + tenant) into `EncryptAtRest`/`DecryptAtRest`, with a new envelope version `k2:` for the transition.
- Derive per-purpose subkeys with HKDF-SHA256 from the master key (`info="maintainerd/at-rest/v1/<purpose>"`). Require the master key as `base64:`-encoded 32 random bytes (reject printable-only 32-char strings in production, or document `openssl rand -base64 32`).
- Remove the untagged-plaintext fallback (or gate it behind an explicit one-time migration flag).
- Skip webhook delivery and mark it failed when the decrypted secret is empty.

## Acceptance criteria
- [ ] A ciphertext copied from tenant A's row to tenant B's row fails to decrypt.
- [ ] Distinct subkeys are used for secrets versus signing-key storage (unit-tested via HKDF vectors).
- [ ] `SafeDecryptAtRest` never returns undecryptable input as plaintext.
- [ ] Webhook delivery refuses to sign with an empty secret.

## Tests to add
- `encrypt_test.go`: AAD mismatch, HKDF derivation determinism, rejection of untagged garbage.
- `webhook_delivery_test.go`: empty decrypted secret leads to dead-letter or an error, with no POST.

## Related
- 01-token-cross-domain (DB-stored signing keys use this same key), 06-idp-users-privacy (IdP client secrets), PLT-017.

## Fix 2026-11-28
- `attemptOnce` (`internal/app/webhook_delivery.go`): when `SafeDecryptAtRest` returns "" for the endpoint's signing secret, the delivery is logged and dead-lettered ("webhook signing secret could not be decrypted") without sending a request, and it does not count toward the endpoint's quarantine threshold (the receiver did nothing wrong). Secrets are always generated at create, so a legitimately empty secret does not exist.
- Tests: `TestAttemptOnce_UndecryptableSecretIsNotDelivered` (failed before the fix: an attempt was recorded instead of a dead letter).

---

## Fix 2026-11-28 (second pass)
Item 3 done (commit `e8398b7d`). `SafeDecryptAtRest` no longer returns undecryptable untagged input as "legacy plaintext". It logs (with `tagged=true|false`) and returns "", exactly as it already did for tagged values. Its callers treat "" as "no usable secret" and fail closed: TOTP verification fails, the IdP client secret is empty, and webhook delivery is dead-lettered (first pass). The project has no pre-encryption rows, so nothing legitimate depended on the fallback.
Tests: `TestSafeDecryptAtRest/returns_empty_on_decrypt_failure` and `TestKeyRotation…/untagged_plaintext_is_refused` replace the two cases that asserted the old fallback; both fail on the old code. The MFA service fixtures now store sealed seeds (new test helper `sealTOTPSecret`). The crypto, mfa, idp, app, webhook, authn and setup packages pass.
Left:
- Item 1, AAD binding a ciphertext to table, column, tenant and row. It needs that context at every `EncryptAtRest`/`DecryptAtRest` call site plus a `k2:` envelope; not started.
- Item 2, HKDF per-purpose subkeys and refusing printable 32-char master keys. It needs the same envelope versioning; not started.

## Fix 2026-11-28 (sweep)
Commit `01d1daad`. Items 1 and 2.
- New envelope `k2:<key-id>:<b64>`: AES-256-GCM under an HKDF-SHA256 subkey of `APP_ENCRYPTION_KEY` (`info=maintainerd/at-rest/v2/secret`, stdlib `crypto/hkdf`), with AAD = `crypto.AtRestContext(purpose, owner)` = `"<table>.<column>:<tenant_id>"`. Purposes are shared constants (`crypto.Purpose*`) so writer and reader cannot drift: clients (`clients.secret`, shared by `secret_encrypted` and `previous_secret_encrypted` because rotation moves the value between them), IdP client secret, webhook secret, email password, SMS auth token (all bound to the row's tenant), TOTP seed (bound to the user id). The row UUID is not in the AAD: several rows are encrypted before insert, when the id does not exist yet; tenant + column meets the acceptance test.
- `EncryptAtRest(plaintext, aad)` / `DecryptAtRest(ciphertext, aad)` / `SafeDecryptAtRest(value, aad)`; an empty context is refused on encrypt. Every call site passes it; the email/SMS factories now select `tenant_id`.
- Existing rows stay decryptable: `k1:` (master key, no AAD) and untagged values are still read, and are rewritten as `k2:` when the secret is next saved. Rows that are never re-saved keep the weaker k1 binding until then; no bulk re-encryption job was added.
- Signing-key storage: separate subkey (`info=maintainerd/at-rest/v2/signing-key`) under the new KEK id `aes256gcm-hkdf-v2` in `signing_keys.key_encryption_key_id`; `aes256gcm-v1` rows still open with the master key.
- `config.Init` refuses, in production only, an `APP_ENCRYPTION_KEY` made only of printable ASCII (use `openssl rand -base64 32` as `base64:<value>`, which quickstart already does). `APP_ENCRYPTION_KEYS_PREVIOUS` entries now accept the `base64:` form, so a rotated-out key can be moved there verbatim (before, a base64 key failed the 32-byte check once retired).
- Tests: `TestEncryptAtRest_BindsStorageContext` (other tenant / other column fails), `TestDecryptAtRest_LegacyK1StillDecrypts`, `TestDeriveSubkey_DistinctPerPurpose`, `TestSigningKeyStorage_UsesSubkey`, `TestIdentityProvider_DecryptedProviderClientSecret/set_column_decrypts` (copied to tenant 8 decrypts to ""), `TestCheckEncryptionKeyMaterial`, `TestInit/printable_APP_ENCRYPTION_KEY_refused_in_production`, `TestInit/retired_keys_accept_the_base64_form`. None built or passed on the old code. Config test fixtures moved to a base64 random key. Packages crypto, config, mfa, idp, notifier, webhook, email, sms, oauth, client, app pass.
- Upgrade note: a production deployment with a printable `APP_ENCRYPTION_KEY` must rotate it (new base64 key, old one in `APP_ENCRYPTION_KEYS_PREVIOUS`). The signing-key loader now also tries `APP_ENCRYPTION_KEYS_PREVIOUS` (commit `cac6e430`), so that rotation does not strand DB-stored signing keys. Test `TestRowPrivateKey_StorageVersions` (v2 and v1 rows, before and after rotation; failed after rotation on the old loader).
