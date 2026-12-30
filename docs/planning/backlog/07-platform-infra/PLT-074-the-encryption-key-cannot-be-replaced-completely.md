# PLT-074: The encryption key cannot be replaced completely

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Gap |
| Severity | Medium |
| Confidence | Confirmed (code read, 2026-12-30) |
| Mode | Both |
| Component | cmd/server, internal/platform/runner, internal/oauth |

## Problem

- `APP_ENCRYPTION_KEYS_PREVIOUS` lets old rows be read after a new `APP_ENCRYPTION_KEY`, but a row moves to the new key only when somebody saves its secret again. An authenticator app is never saved again, so the old key could never be removed. After a leak of the key that is the one thing to do.
- The documents said that passkeys are sealed with the key. They are public keys and are not.

## Change

- `auth reencrypt` seals every stored secret (applications, sign-in providers, webhooks, email, SMS, authenticator apps) and every stored signing key under the current key, in batches, while the server runs. A second run finds nothing to do. A value that no configured key opens stays as it is, is named in the log, and makes the command fail, so nobody removes a key that is still needed.
- [How to replace the key](../../../operations/operator-runbook.md#replacing-the-encryption-key).

## Tests

`TestReencryptColumn`, `TestReencryptSigningKeys`, `TestRunReencrypt`; `TestReencryptSecrets_KnowsEveryEncryptedColumn` fails when a new encrypted column is not in the list; ENC-01 and ENC-02 by hand.
