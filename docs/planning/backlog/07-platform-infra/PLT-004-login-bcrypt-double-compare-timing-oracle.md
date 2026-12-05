# PLT-004: Wrong-credential logins for existing users cost two bcrypt operations, unknown users cost one: a timing oracle for user enumeration and a 2x CPU amplifier

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/security/hash.go`, `internal/authn/service_login.go` |
| Standard | OWASP ASVS V2.2.1 / V3.x (account enumeration), CWE-208 (Observable Timing Discrepancy), CWE-204 |

## Summary
`compareBcrypt` first tries the SHA-256 pre-hashed input and, on failure, tries again with the raw input "for legacy hashes". A wrong password for an **existing** bcrypt user therefore runs two full cost-12 bcrypt computations. The anti-enumeration dummy path for a **non-existent** user runs exactly one. The ~1 bcrypt (~200-300 ms) difference is easy to measure remotely and tells an attacker which usernames or emails exist. Every failed guess also costs the server double CPU. The legacy branch protects no data: nothing in the codebase writes un-prehashed bcrypt passwords, and the project is pre-release.

## Evidence
`internal/platform/security/hash.go:134-139`:
```go
func compareBcrypt(hash, secret []byte) bool {
    if bcrypt.CompareHashAndPassword(hash, bcryptInput(secret)) == nil {
        return true
    }
    return bcrypt.CompareHashAndPassword(hash, secret) == nil
}
```
`internal/authn/service_login.go:953-958`:
```go
if lookupOK && user != nil && user.Password != nil {
    return security.ComparePassword([]byte(*user.Password), []byte(password))
}
_ = bcrypt.CompareHashAndPassword(security.GetDummyBcryptHash(), []byte(password)) // intentional dummy hash comparison
return false
```
- `HashPassword`/`HashClientSecret` (`hash.go:37,76`) always pre-hash. `grep bcrypt.GenerateFromPassword` finds no writer of raw-input password or client-secret hashes (`security.go:324` dummy hash and backup codes are separate paths).
- Tenants using `argon2id`/`scrypt`/`pbkdf2` (`hash.go:155-178`) have a different cost profile from the bcrypt dummy, which leaks both existence and the tenant's hash algorithm.
- `CompareClientSecret` (`hash.go:122-129`) has the same double cost on every failed `client_secret` check at `/oauth/token`.

## Impact / failure scenario
An attacker times `POST /api/v1/login` for candidate emails. "Invalid credentials" responses that are ~250 ms slower identify registered accounts, which feeds credential stuffing and phishing. The generic error message and the dummy-hash effort are undone. Each invalid login against a real account also doubles bcrypt CPU, cheapening a CPU-exhaustion attack.

## Root cause
A backward-compatibility fallback that runs a second full hash on mismatch, while the dummy path was calibrated for a single comparison.

## Recommended fix
- Remove the raw-input fallback in `compareBcrypt` (pre-release, no legacy rows). If a migration path is ever needed, mark legacy hashes explicitly (for example a prefix) and branch on the stored format, as `detectPasswordHashFormat` already does for KDFs.
- Make the non-existent-user path run the same work as the real path: `security.ComparePassword(dummyHashForTenantPolicy, password)` using the tenant's configured algorithm and a pre-hashed dummy.

## Acceptance criteria
- [ ] A failed comparison for an existing bcrypt user performs exactly one bcrypt computation.
- [ ] The unknown-user path performs the same algorithm and cost as the tenant's configured hash.
- [ ] `CompareClientSecret` performs one hash computation on mismatch.

## Tests to add
- Unit test with an instrumented comparator (or a counting wrapper around the hash seam) asserting one KDF invocation per `ComparePassword` miss.
- Login service test asserting the dummy path and the wrong-password path invoke the same hashing function the same number of times, for bcrypt and argon2id policies.

## Related
- 03-authn-mfa-sessions (login enumeration resistance). `internal/authn/service_forgot_password_timing_test.go` shows the team already tests timing parity for forgot-password.

## Fix 2026-11-28 (second pass)
Partial, commit `e0bd1f06`. `compareBcrypt` runs exactly one bcrypt, on the sha256 prehash, the only form `HashPassword` and `HashClientSecret` write; the raw-input fallback is removed. So a failed comparison for an existing bcrypt user costs one bcrypt, matching the unknown-user dummy path (the login dummy is a single `CompareHashAndPassword` at the same cost), and `CompareClientSecret` does one hash on a miss. Backup codes are unaffected: they use their own `bcrypt.CompareHashAndPassword` on raw codes.
Test: `TestComparePassword_NoRawBcryptFallback` (raw-hash password and client secret no longer verify). It replaces `TestComparePassword_LegacyRawBcryptFallback` and failed on the old code. Seven test fixtures in user and authn that built raw bcrypt password hashes now use `security.HashPassword`. The security, user, authn, oauth, client, mfa, setup and idp packages pass.
Left: acceptance item 2, a dummy path for tenants on argon2id/scrypt/pbkdf2. The unknown-user path is still bcrypt, so those tenants' timing still differs. It needs the tenant's policy at the dummy call in `authn/service_login.go`.

## Fix 2026-11-28 (sweep)
Commit `dfc86940`. Acceptance item 2. The default password policy hashes with argon2id, but the unknown-user dummy was a bcrypt comparison, so for every default tenant a missing account answered in bcrypt time and an existing one in argon2id time.
- `security.DummyPasswordHash(algorithm)` returns a cached hash in the exact format `HashPasswordWithPolicy` writes for that algorithm (argon2id, scrypt, pbkdf2, bcrypt; unknown falls back to the bcrypt dummy). `verifyLoginPassword` takes the tenant's `HashAlgorithm` and runs `ComparePassword` against that dummy when there is no usable user.
- `Login` loads the tenant's password policy on every attempt (found or not), so the policy read itself does not differ between the two paths.
- Residual, by design: a user whose stored hash predates a policy change still verifies in their stored algorithm.
- Test: `TestDummyPasswordHash_UsesTheTenantAlgorithm` (did not build before). Security and authn packages pass. The authn wiring has no timing test (would be flaky).
