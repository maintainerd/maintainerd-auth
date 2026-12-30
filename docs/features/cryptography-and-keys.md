# Cryptography & Key Management

> How maintainerd-auth signs JWTs (RS256 or PS256), rotates and publishes its signing keys, binds tokens to client keys (DPoP), and encrypts secrets at rest.

| | |
|---|---|
| **Status** | Implemented |
| **Code** | `internal/platform/jwt`, `internal/platform/crypto`, `internal/platform/dpop`, `internal/oauth` (signing-key store, rotation runner, JWKS) |
| **Endpoints** | `GET /.well-known/jwks.json` (public key set); `GET /.well-known/openid-configuration` (advertises `jwks_uri`) |
| **Storage** | `signing_keys` table (migration `073_create_signing_keys_table.go`); in-memory process key store when the key comes from env |
| **Config** | `JWT_PRIVATE_KEY` / `JWT_PUBLIC_KEY`, `JWT_KEY_ID`, `APP_PUBLIC_HOSTNAME`, `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEYS_PREVIOUS` |

## Overview

This feature covers every cryptographic primitive the auth server relies on:

- **JWT signing & verification** — RS256, or PS256 when the tenant's token policy says so, over an RSA-2048+ key, with a `kid` on every token and a multi-key JWKS so tokens signed by a just-rotated key still verify.
- **Signing-key lifecycle** — one key set in `signing_keys` shared by every replica, seeded by the required `JWT_PRIVATE_KEY`; on-demand rotation, retirement and compromise through the signing-keys API; a retention window measured from when a key stopped signing.
- **PKCE, hashing, and secure randomness** (`internal/platform/crypto`) — S256 PKCE validation, SHA-256 hashing of codes/tokens before storage, CSPRNG identifiers/OTPs, and AES-256-GCM envelope encryption for secrets at rest.
- **DPoP** (`internal/platform/dpop`) — RFC 9449 proof-of-possession that binds an access token to a client's ephemeral key via `cnf.jkt`.

The token-*content* settings (algorithm, extra-claim lists) are documented in [security-settings.md](./security-settings.md). This doc is the crypto/key-material source of truth.

## How it works

### JWT signing

1. At startup `InitJWTKeys` loads `JWT_PRIVATE_KEY`, then `oauth.InitSigningKeys` registers it in `signing_keys` and loads the table's active keys (see [Signing-key ownership](#signing-key-ownership--rotation)) into a process-global `keyStore` (`internal/platform/jwt/jwt.go`). The store holds one **signing** key + `kid`, plus every other active key for verification.
2. Token issuance (`GenerateAccessToken*`, `GenerateIDToken*`, `GenerateRefreshToken*`, `GenerateLogoutToken`, step-up challenge tokens) builds the claim set, then calls `generateTokenWithAlgorithm` (`jwt.go`) which signs with the active key and stamps `token.Header["kid"]`.
3. **Algorithm**: the default algorithm is **RS256** (`jwt.go`). `generateTokenWithAlgorithm` also accepts `PS256` (RSA-PSS over the same RSA key), which every token path passes when the tenant's `token_config.signing_algorithm` selects it; `ES256` is rejected (`jwt.go`) because the store holds no ECDSA key.

### JWT validation

`ValidateToken` (`jwt.go`) parses with a **fixed 30s clock-skew leeway** (`tokenValidationLeeway`, `jwt.go` — deliberately NOT a per-tenant value, to preserve tenant isolation) and:

1. Enforces the signing method: RSA methods must be RS256, RSA-PSS must be PS256; anything else (including `alg:none`, HMAC, or unexpected RSA variants) is rejected — this is the algorithm-confusion guard (`jwt.go`).
2. Resolves the verification key **by `kid`** via `keyStore.verificationKey` (`jwt.go`): the active key, or any retiring key still inside the window. A token with no `kid` falls back to the active key.
3. Runs `validateTokenClaims` (`jwt.go`): requires `sub`/`aud`/`iss`/`iat`/`exp`/`jti`, and requires `iss` to equal the one issuer, `APP_PUBLIC_HOSTNAME` (`validateIssuerClaim` → `IsSelfIssued`, `token_type.go`).
4. Optionally consults a JTI denylist (`SetJTIChecker`) to reject explicitly revoked tokens.

`ValidateAccessTokenWithContext` (`token_type.go`) layers a **token-type** check on top so an ID token cannot be replayed as a Bearer access token.

### Issuer

Access tokens carry the header `typ: at+jwt` (RFC 9068 §2.1); ID, refresh and logout tokens keep `typ: JWT`.

The `iss` value is **`APP_PUBLIC_HOSTNAME`**, validated and normalized once at config load (https only — http just for localhost with `APP_ENV=development` — no query, fragment or credentials, trailing `/` stripped). `jwt.TokenIssuer` returns it, and discovery, every token kind and the step-up/WIF tokens use it. `validateIssuerClaim` accepts exactly that one issuer and nothing when it is unset. Tenant isolation does not come from `iss` (one issuer serves every tenant) but from the `client_id` and `tenant_id` claims.

### Signing-key ownership & rotation

`JWT_PRIVATE_KEY`/`JWT_PUBLIC_KEY` are required (`config.Init` fails without them). The `signing_keys` table is the one key set all replicas share (`internal/oauth/startup_signing_key.go`):

- **Boot** (`InitSigningKeys`): the env key is registered as a row holding only its public key (`key_encryption_key_id = 'env'`; the private key stays in the environment). Startup fails if `JWT_KEY_ID` already names a different key. Then every active global row is loaded: the **newest row whose `created_at` has passed and whose private key is available signs**, every other active row verifies only. A `created_at` is when a key starts signing; a row dated ahead is a key published early by scheduled rotation.
- **Sync**: every replica reloads the set every minute (`StartSigningKeySync`), right after a local rotate/retire/compromise, and (at most every 5 s) when a token carries a `kid` it does not hold. A key whose row stops being `active` stops signing and verifying on every replica within a minute.
- **Rotate** (`POST /oauth/signing-keys/rotate`, `rotateGlobalSigningKey` via the key rotation service): generate RSA-2048 → persist as a new `active` row (private key AES-256-GCM encrypted with `APP_ENCRYPTION_KEY`) → reload, so it signs **only after commit**. Previous keys keep verifying and stay in JWKS. A key is retired once it has been **superseded** (stopped signing) for longer than `RefreshTokenTTL` (7 days) plus a minute of clock skew (a first-party refresh token left unused for longer than that needs a new sign-in; app refresh tokens are opaque and not affected); a key stops signing when the next newer key's `created_at` passes, so this needs no extra column.
- **Scheduled rotation** (`SIGNING_KEY_ROTATION_DAYS`, off by default; `StartSigningKeyRotation`, `rotateIfDue`, PLT-039): every 10 minutes the replica holding an advisory lock checks whether the signer has signed for the period. If so it stores the next key as an `active` row dated `signingKeyPublishLead` (1 h 1 min) ahead: JWKS publishes it at once, and every replica makes it the signer when that time passes, so relying parties that cache JWKS for an hour hold it before the first token it signs. Superseded keys are retired as on a manual rotation. Each rotation is audited as `signing_key.scheduled_rotate`.
- **Retire** (`…/{kid}/retire`): refused for the last active key, for the key that is signing, and for a key that stopped signing less than `RefreshTokenTTL` plus one minute of clock skew ago (`retireNotBefore`), since its tokens may still be valid; otherwise the row is retired and leaves JWKS and the verifier. Compromise is the path for a key that must go at once.
- **Compromise** (`…/{kid}/compromise`): the row is marked compromised (no last-key guard), and if it was signing a fresh key is rotated in. It leaves JWKS at once and stops verifying on every replica within a minute.

Without `SIGNING_KEY_ROTATION_DAYS`, nothing rotates on a timer. To replace the env key, set a new key **and a new `JWT_KEY_ID`** and redeploy; it becomes the newest row and signs.

### JWKS publication

`GET /.well-known/jwks.json` (`internal/oauth/handler_discovery.go`) publishes the active global rows of `signing_keys` (`keySvc.ListJWKS`), so a retired or compromised key leaves every replica's JWKS at once. The in-memory set is served only when the table cannot be read. Each entry is `{kty:"RSA", use:"sig", kid, n, e}` with **no `alg`**: the same RSA key signs RS256 or PS256 depending on the tenant's token policy, and `alg` is optional (RFC 7517 §4.4). Discovery lists `id_token_signing_alg_values_supported: ["RS256","PS256"]`.

### PKCE, hashing & randomness (`internal/platform/crypto`)

- **PKCE**: `ValidatePKCEChallenge` (`pkce.go`) requires `S256` only, a 43–128 char verifier matching the RFC 7636 charset, and `BASE64URL(SHA256(verifier)) == code_challenge`. `plain` is unsupported.
- **Hashing before storage**: authorization codes, refresh tokens, and OAuth browser-binding secrets are stored as `BASE64URL(SHA256(...))` — the raw values are never persisted (`pkce.go`).
- **Randomness**: all identifiers/OTPs draw from `crypto/rand` — `GenerateIdentifier`, `GenerateRandomString` (`rand.go`), `GenerateOTP` (`otp.go`), and the JWT `GenerateSecureID` / `generateSecureJTI` (`jwt.go`, which panic on RNG failure rather than emit weak IDs).
- **Encryption at rest**: AES-256-GCM with a random 12-byte nonce prepended to the ciphertext. New values are tagged `k2:<key-id>:<b64>`: they are sealed under an HKDF-SHA256 subkey of `APP_ENCRYPTION_KEY` (`info=maintainerd/at-rest/v2/secret`) with the storage context as AAD (`crypto.AtRestContext`: table, column and owning tenant, or user for TOTP seeds), so a ciphertext copied to another tenant's row or another column does not decrypt. `key-id` is a truncated SHA-256 fingerprint of the master key, so `APP_ENCRYPTION_KEY` can rotate while retired keys (`APP_ENCRYPTION_KEYS_PREVIOUS`) still decrypt old rows. Older `k1:` (master key, no AAD) and untagged values still decrypt and are rewritten as `k2:` the next time the secret is saved, or all at once with `auth reencrypt` ([how to replace the key](../operations/operator-runbook.md#replacing-the-encryption-key)). DB-stored signing private keys use a separate HKDF subkey (`key_encryption_key_id = aes256gcm-hkdf-v2`; `aes256gcm-v1` rows stay readable). `SafeDecryptAtRest` fails **closed** (logs and returns empty).

### DPoP (RFC 9449)

`internal/platform/dpop` binds tokens to a client's ephemeral key so a stolen bearer token is useless without the private key. It is wired into the token endpoint (`internal/oauth/handler_token.go`).

1. On the token request the client sends a `DPoP` proof JWT. `ValidateProof` (`dpop.go`) checks `typ=dpop+jwt`, extracts the embedded JWK, verifies the proof signature (EC or RSA), and validates `jti`/`htm`/`htu`/`iat` (proof max age 5 min) and, when present, `ath`.
2. The RFC 7638 **SHA-256 JWK thumbprint** is computed and embedded as `cnf.jkt` in the issued access token; the token's `token_type` becomes `DPoP` (`jwt.go`).
3. On refresh, the stored `DPoPJKT` is compared to the presented thumbprint with a **constant-time** compare (`service_token.go`).
4. **Replay prevention**: the proof `jti` is denylisted in Redis (`JTIStore`) scoped by thumbprint (`dpop:<thumbprint>:<jti>`); cache errors fail closed. A `DPoP-Nonce` challenge mechanism (`nonce.go`, `StoreNonceManager`) is available via `SetDPoPNonceGate`.
5. `htu` matching (`dpop.go`) is case-insensitive on scheme/host but **case-sensitive on path**, excluding query/fragment.

## Implementation

| Concern | File / symbol |
|---|---|
| Process key store (signer + verify-only keys, `kid` lookup, reload on unknown `kid`) | `internal/platform/jwt/jwt.go` (`keyStore`, `InstallKeySet`, `SetKeyRefresher`) |
| Env key load + RSA-2048 min-strength validation | `jwt.go` (`InitJWTKeys`), `jwt.go` (`validateKeyStrength`, `MinKeySize=2048`) |
| Token issuance (access/ID/refresh/logout/step-up) | `jwt.go` |
| Sign + algorithm select (RS256 default, PS256 per tenant, ES256 rejected) | `jwt.go` (`generateTokenWithAlgorithm`) |
| Validation + algorithm-confusion guard + JTI denylist | `jwt.go` (`ValidateToken`), `jwt.go` (`validateTokenClaims`) |
| Token-type gate + single-issuer check (fail-closed) | `internal/platform/jwt/token_type.go` (`IsSelfIssued`, `validateIssuerClaim`) |
| Issuer: `APP_PUBLIC_HOSTNAME` validated/normalized at load | `internal/platform/config/config.go` (`normalizeIssuer`), `internal/platform/jwt/issuer.go` |
| DB signing-key model / migration | `internal/oauth/model_signing_key.go`, `migration/073_create_signing_keys_table.go` |
| Env key registration, key-set sync, rotate | `internal/oauth/startup_signing_key.go` (`InitSigningKeys`, `StartSigningKeySync`, `rotateGlobalSigningKey`) |
| Retire / compromise | `internal/oauth/service_signing_key.go` |
| Scheduled rotation | `internal/oauth/signing_key_schedule.go`, `cmd/server/workers.go` |
| JWKS endpoint (active rows; memory only if the DB fails) | `internal/oauth/handler_discovery.go` |
| PKCE S256 / hashing / PKCE-gen | `internal/platform/crypto/pkce.go` |
| CSPRNG identifiers / random strings / OTP | `internal/platform/crypto/rand.go`, `otp.go` |
| AES-256-GCM envelope encryption + key-id tagging | `internal/platform/crypto/encrypt.go` |
| DPoP proof validation / thumbprint / replay | `internal/platform/dpop/dpop.go`, `keys.go`, `nonce.go` |

**Signing-key algorithm note**: the `signing_keys` CHECK constraint allows `RS256/384/512, ES256/384/512, EdDSA`, but the code only ever generates and installs **RSA** keys, stored as `RS256` (`startup_signing_key.go`).

## Configuration

| Env var | Default | Purpose |
|---|---|---|
| `JWT_PRIVATE_KEY` / `JWT_PUBLIC_KEY` | required | PEM RSA key pair; the boot key, registered in `signing_keys` at startup. |
| `JWT_KEY_ID` | `maintainerd-auth-key-1` | `kid` of the env key. Must change when the env key changes. |
| `APP_PUBLIC_HOSTNAME` | required | The issuer: https URL (http only for localhost in development), no query/fragment; trailing `/` stripped. Startup fails otherwise. |
| `APP_ENCRYPTION_KEY` | required, 32 bytes | AES-256 key for encrypt-at-rest and for encrypting DB-stored signing-key private keys (`config.go`). |
| `APP_ENCRYPTION_KEYS_PREVIOUS` | unset | Comma-separated 32-byte retired keys, decrypt-only, for rotating `APP_ENCRYPTION_KEY` (`config.go`). |
| `SECRET_REFRESH_PERIOD_SECONDS` | `300` | How often the secret-refresh runner reloads env-provided key material (`runner/secret_refresh.go`). |

No per-tenant signing keys exist — one key set serves all tenants; a tenant's token policy only picks RS256 or PS256.

## Security considerations

- **Algorithm confusion is blocked** at validation: only RS256/PS256 RSA methods are accepted; `alg:none`, HMAC, and mismatched RSA variants are rejected (`jwt.go`).
- **Minimum key strength** RSA-2048 is enforced on every loaded/installed key (`validateKeyStrength`); env key pairs are additionally checked for `N`/`E` consistency.
- **Issuer check** is exact and fail-closed: only `APP_PUBLIC_HOSTNAME`, and nothing when it is unset. Tenant isolation comes from `client_id`/`tenant_id`.
- **Rotation never orphans tokens**: a superseded key keeps verifying and stays in JWKS for one `RefreshTokenTTL` (7d) after it stopped signing, on every replica and across restarts; a new signer is installed only after its row commits, and a failed rotation leaves the previous key signing.
- **Clock-skew leeway is fixed at 30s** and intentionally not tenant-configurable, closing a prior last-writer-wins tenant-isolation hole (`jwt.go`).
- **Secrets at rest** use authenticated AES-256-GCM; the key-id tag makes encryption-key rotation possible and makes a lost key diagnosable instead of silently returning ciphertext. Signing-key private keys stored in the DB are encrypted with `APP_ENCRYPTION_KEY` (`aes256gcm-v1`), falling back to plaintext storage only when no key is configured.
- **DPoP** turns a stolen bearer token into a non-credential: the `cnf.jkt` binding, constant-time thumbprint compare on refresh, per-thumbprint replay denylist, and fail-closed cache behavior all resist theft and replay.
- **CSPRNG everywhere**: identifiers, OTPs, JTIs, GCM nonces, and DPoP nonces all draw from `crypto/rand`; JTI/ID generation panics rather than degrade to weak randomness.

## Related

- [./authentication.md](./authentication.md) — login flows that mint the tokens signed here (AMR/ACR, step-up).
- [./sessions.md](./sessions.md) — refresh-token rotation, revocation, and the JTI denylist that validation consults.
- [./security-settings.md](./security-settings.md) — per-tenant token/clock-skew config surface.
- [./federation.md](./federation.md) — multi-issuer validation and `IsSelfIssued` classification.
- [./setup-and-bootstrap.md](./setup-and-bootstrap.md) — startup key selection (env vs. DB) and required env vars.
- [./multi-tenancy.md](./multi-tenancy.md) — how a tenant is told apart when every tenant shares one issuer and key set.
