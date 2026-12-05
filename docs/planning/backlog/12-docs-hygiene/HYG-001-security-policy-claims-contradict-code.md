# HYG-001: SECURITY.md threat model and security table contradict the code and the other docs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs |
| Severity | Medium |
| Confidence | Confirmed (each line compared with the code) |
| Mode | Both |
| Component | `SECURITY.md`, `internal/platform/security/hash.go`, `internal/platform/security/security.go`, `internal/mfa/service_mfa.go` |
| Standard | OpenSSF Baseline OSPS-VM (security policy), OWASP ASVS V1 (documented threat model) |
| Found | Re-audit 2026-11-28 |

## Summary
SECURITY.md is the first thing a security researcher or adopter reads. Six of its claims are wrong: no version is "supported", the port roles are mixed up, the CSRF cookie setting, bcrypt cost, the encryption function name and the PKCE rule do not match the code. Two code comments about bcrypt cost are also wrong.

## Evidence
| SECURITY.md says | Code / other docs |
|---|---|
| `:5-8` only `1.x.x` is supported; `< 1.0` is "development only" | the only release is `0.1.0` (`CHANGELOG.md:8`, git tag `v0.1.0`) — so no supported version exists |
| `:33` "Internal network → Management port (8080)" | 8080 is the control plane; the management port is 8082 (`README.md:75-79`, `internal/server/router.go:145-158`). 8082 (unauthenticated `/metrics`, `/openapi.json`) is missing from the table |
| `:63` "CSRF … SameSite=Strict" | default is `lax` (`internal/platform/config/config.go:300`, `internal/platform/cookie/cookie.go:19-27`), and `docs/contributing/environment-variables.md:53` tells operators to keep `lax` |
| `:43,73,79` "Bcrypt cost ≥ 12" | MFA backup codes use `bcrypt.DefaultCost` (10) (`internal/mfa/service_mfa.go:610`) |
| `:76` "AES-256 via `crypto.EncryptAtRest`" | no such function; it is `crypto.EncryptString` (`internal/platform/crypto/encrypt.go:67`) |
| `:80` "PKCE S256 required" | PKCE is required only when the client/tenant policy `RequirePKCE` is on (`internal/oauth/pkce_policy.go:9-27`, `service_authorize.go:277`); when sent, only S256 is accepted |

Code comments that say the same wrong thing:
- `internal/platform/security/hash.go:21-23`: "`BcryptCost` is the work factor used for **all** bcrypt hashes" — not true for backup codes (above).
- `internal/platform/security/security.go:323`: "GenerateFromPassword with DefaultCost" — the call on :324 uses `BcryptCost`.

## Impact / failure scenario
A researcher scopes a report against the wrong port, or assumes SameSite=Strict blocks a CSRF vector that `lax` allows. An adopter reading "no supported version" has no promise of fixes. Reviewers trust the bcrypt comment and miss the cost-10 hashes.

## Root cause
SECURITY.md was written as a target description and not updated when the cookie default, port layout and PKCE policy changed.

## Recommended fix
Docs-first; no behaviour change unless an owner decides otherwise:
1. Supported versions: `0.1.x` (pre-release) supported.
2. Trust boundaries: 8080 control plane (internal, authenticated), 8081 data plane (public), 8082 management (internal, unauthenticated).
3. CSRF row: "SameSite=Lax by default (configurable), plus double-submit CSRF token".
4. Bcrypt: either switch backup codes to `security.BcryptCost` (existing codes stay valid — bcrypt stores its cost in the hash) — decision for the AUN/MFA owner — or say "cost 12 for passwords and client secrets, 10 for backup codes". Fix both code comments to match.
5. `crypto.EncryptString`; "PKCE: S256 only; required per client/tenant policy".
Preserves all current behaviour.

## Acceptance criteria
- [ ] Every row in the Evidence table matches the code.
- [ ] `hash.go:21` and `security.go:323` comments are true.
- [ ] 8082 is in the trust-boundary table.

## Tests to add
- None for the docs. If backup codes move to `BcryptCost`, a unit test asserting `bcrypt.Cost(hash) == security.BcryptCost` for a generated backup code.

## Related
PLT-017 (README rotation claim), HYG-002 (OpenAPI), ARC-015 (contributing docs drift)

## Fix 2026-11-28
Docs and comments only; no behaviour change (backup codes stay at bcrypt cost 10 — documented, not changed; moving them to `security.BcryptCost` is an owner decision and existing hashes would stay valid).

- `SECURITY.md` rewritten against the current code: supported version `0.1.x` (pre-release); trust boundaries now list 8081 data plane, 8080 control plane (`/api/v1` gated by `RequireManagementClient`) and 8082 management (unauthenticated `/metrics`, `/openapi.json`); session cookies SameSite=Lax by default, `__Host-csrf` itself Strict; bcrypt 12 for passwords/client secrets (tenant may pick argon2id/scrypt/PBKDF2), 10 for MFA backup codes; `crypto.EncryptString` (AES-256-GCM); PKCE S256-only, always required for public clients and by the default tenant policy `require_pkce: true`; JWT RS256/PS256 allowlist; signing keys via `SECRET_PROVIDER` (default `env`); DB TLS required in production, Redis TLS opt-in, HSTS in production; `auth_events` append-only by trigger; nonce rule stated as coded (state is not enforced).
- Comments fixed: `internal/platform/security/hash.go` (`BcryptCost` no longer claims "all" hashes), `internal/platform/security/security.go` (dummy hash uses `BcryptCost`), and `internal/platform/middleware/csrf.go` (claimed session cookies are SameSite=Strict).
- Tests: none (docs/comments only).
