# PLT-017: Startup can never take the documented DB-backed signing-key path (config requires `JWT_PRIVATE_KEY`), so auto-rotation never runs and the operator docs describe controls that do not exist

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code + existing unit test) |
| Mode | Both |
| Component | `cmd/server/bootstrap.go`, `cmd/server/workers.go`, `internal/platform/config/config.go`, `docs/features/cryptography-and-keys.md`, `docs/operations/operator-runbook.md`, `docs/contributing/environment-variables.md` |
| Standard | NIST SP 800-57 Pt.1 §5.3 (cryptoperiods); OWASP ASVS V6.4.2 (key rotation) |

## Summary
`cmd/server` is written for two key-ownership models: an env-owned key (no auto-rotation) and a DB-owned auto-generated key ("self-host default") rotated every `JWT_KEY_ROTATION_PERIOD_SECONDS`. `config.Init` loads `JWT_PRIVATE_KEY`/`JWT_PUBLIC_KEY` with the **required** `loadSecret` and aborts startup if either is missing, so `jwtEnvLoaded` is always true. As a result, `EnsureGlobalSigningKeyFromDB` and `StartSigningKeyRotationRunner` are unreachable, every deployment runs a single never-rotated key, and three docs describe behaviour the binary cannot exhibit. The runbook's rotation procedure references a variable and a signal handler that do not exist.

## Evidence
`internal/platform/config/config.go:224-229`:
```go
if JWTPrivateKey, err = loadSecret("JWT_PRIVATE_KEY"); err != nil {
    return fmt.Errorf("failed to load JWT private key: %w", err)
}
if JWTPublicKey, err = loadSecret("JWT_PUBLIC_KEY"); err != nil {
```
`loadSecret` errors when the key is absent or empty (`secret_manager.go:257-270`). The behaviour is pinned by `config_test.go:172-179` ("missing JWT_PRIVATE_KEY" → error).
`cmd/server/bootstrap.go:58-65,97-102`: `jwtEnvLoaded := len(config.JWTPrivateKey) > 0` gates `oauth.EnsureGlobalSigningKeyFromDB`, which is now dead.
`cmd/server/workers.go:65-70`: the rotation runner starts only when `JWT_PRIVATE_KEY` is empty, so it never starts.
Docs that disagree:
- `docs/features/cryptography-and-keys.md` §"Signing-key ownership & rotation": the "DB-owned key (self-host default) … Trigger `JWT_PRIVATE_KEY` unset" row, and the config table "When unset, the DB-backed key path is used".
- `docs/contributing/environment-variables.md:113-114`: `JWT_KEY_ROTATION_PERIOD_SECONDS` "Signing-key rotation period" (ineffective).
- `docs/operations/operator-runbook.md:99-104`: "auto-rotate based on `JWT_KEY_ROTATION_INTERVAL` (default: 30 days)" and `kill -SIGUSR1 1`. Neither the variable nor a SIGUSR1 handler exists (`grep -rn "SIGUSR1\|JWT_KEY_ROTATION_INTERVAL" --include=*.go` finds nothing).

## Impact / failure scenario
Operators believe signing keys auto-rotate daily (or monthly) and plan cryptoperiods and incident response around that. In reality one RSA key signs every token for every tenant indefinitely. In an incident, the documented "force rotation" command does nothing. The internal signing-key lifecycle API (`POST …/signing-keys/rotate`) persists a DB key and installs it in the handling replica only, while other replicas keep signing with the env key. That multi-replica consistency risk is not verified here (see Related).

## Root cause
Making the JWT key required (a hardening change) did not remove or adjust the fallback path, the runner gating, or the docs written for the optional-key design.

## Recommended fix
Decide on one model:
- **Keep env-required:** delete the DB fallback in `bootstrap.go` and the runner gating, and document the manual rotation procedure (deploy a new key while publishing the old public key for one refresh-token TTL; this needs a `JWT_PUBLIC_KEYS_PREVIOUS`-style input). Fix all three docs.
- **Or make the env key optional** (use `loadSecretOptional`), so the DB-owned rotating key really is the default, and keep the docs.

Either way, remove the SIGUSR1/`JWT_KEY_ROTATION_INTERVAL` text from the runbook.

## Acceptance criteria
- [ ] Either a boot without `JWT_PRIVATE_KEY` succeeds and signs with a persisted, rotating DB key, or the dead fallback code is removed.
- [ ] Runbook, env reference and crypto feature doc describe the same rotation mechanism, and it is verified by a test.
- [ ] No doc references `JWT_KEY_ROTATION_INTERVAL` or SIGUSR1 unless implemented.

## Tests to add
- `cmd/server` test (with stubbed `startSigningKeyRotationRunner`, already a var) asserting which runner starts for each supported configuration.
- Config test matching the chosen model.

## Related
- 01-token-cross-domain (JWT signing/JWKS ownership; please verify the internal `signing-keys/rotate` behaviour across replicas when an env key is active).
- PLT-025 (general env/doc drift).

## Re-audit 2026-11-28 (HYG)
Confirmed still valid (`internal/platform/config/config.go:224-229` still uses the required `loadSecret`). Two more places repeat the false claim and should be fixed with it: `README.md:30` ("JWT (RS256) with multi-key JWKS and automatic key rotation") and the comment at `cmd/server/bootstrap.go:58-59` ("If JWT_PRIVATE_KEY is absent the server falls back to a DB-backed auto-generated key"). `docs/contributing/environment-variables.md:16-29` and `DOCKERHUB.md:64,73` are the docs that are right (keys are required).

## Fix 2026-11-28
Chose "keep env-required" (the hardening decision, matching `environment-variables.md` and `DOCKERHUB.md`). The dead DB auto-generate fallback (`EnsureGlobalSigningKeyFromDB`/`ensureGlobalSigningKey`), the never-started DB runner (`StartSigningKeyRotationRunner` + test), the unwired in-memory runner (`runner.StartKeyRotationRunner` + tests) and `JWT_KEY_ROTATION_PERIOD_SECONDS` are removed. Rotation is on demand through the signing-keys API, persisted and applied on every replica (see TOK-003). `bootstrap.go` always runs `InitJWTKeys` then `oauth.InitSigningKeys` (comment corrected); `workers.go` starts the per-replica key-set sync instead of a rotation runner.
- Docs: `README.md:30`, `docs/features/cryptography-and-keys.md` (ownership/rotation/JWKS/config/security sections), `docs/operations/operator-runbook.md` (no SIGUSR1 / `JWT_KEY_ROTATION_INTERVAL`; documents the API and replacing the env key with a new `JWT_KEY_ID`), `docs/contributing/environment-variables.md`, `examples/quickstart/.env.example`.
- Tests: `cmd/server` `TestStartBackgroundWorkers_StartsSecurityRunners` asserts the sync worker starts (failed with the start removed); `key_rotation_wiring_test.go` deleted (the choice it pinned no longer exists). Turning on timed rotation later is a small change: the sync makes it replica-safe, only a single-writer check is needed.
