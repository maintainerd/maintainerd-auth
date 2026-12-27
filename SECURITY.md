# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 0.2.x | ✅ Supported: fixes land on the latest `0.2.x` |
| 0.1.x and older | ❌ Not supported: move to the latest `0.2.x` (it needs a new database) |

There is no 1.0 release yet. Until there is, only the newest `0.2.x` release gets security fixes.

## Reporting a Vulnerability

**Do not open a public issue.** Report it privately on GitHub with
[**Report a vulnerability**](https://github.com/maintainerd/maintainerd-auth/security/advisories/new). Only you and
the maintainers can see the report, and the conversation about it stays there.

Include:
- A detailed description of the vulnerability
- Steps to reproduce
- Affected versions
- Any potential mitigations you've identified

We aim to acknowledge reports within 48 hours and provide a fix timeline within 5 business days. Critical vulnerabilities are typically patched within 72 hours.

## Threat Model

### Trust Boundaries

| Boundary | Description |
|----------|-------------|
| Public internet → Data plane port (8081) | Untrusted — OAuth2/OIDC issuer and public API; all inputs validated |
| Internal network → Control plane port (8080) | Semi-trusted — management API; `/api/v1` requires a token minted for the management client. Keep it off the internet |
| Internal network → Management port (8082) | Trusted network only — **unauthenticated** health probes, Prometheus `/metrics` and `/openapi.json`. Never expose it |
| Application → Database | TLS required in production (startup fails with `DB_SSLMODE=disable`) |
| Application → Redis | TLS when `REDIS_TLS=true` or the address uses `rediss://` |
| Application → External IdP | OIDC/OAuth2 with token validation |
| Webhook (outbound) → External services | HMAC-SHA256 signed, HTTPS only |

### Assets

| Asset | Sensitivity | Protection |
|-------|-------------|------------|
| JWT signing keys | Critical | Loaded through `SECRET_PROVIDER` (env, file, AWS, GCP, Azure, Vault). The default is `env`; use a secret manager in production |
| User passwords | High | Argon2id by default; a tenant may choose bcrypt (cost 12), scrypt or PBKDF2 instead |
| Client secrets | High | Bcrypt cost 12 at rest, shown once at creation |
| MFA backup codes | High | Bcrypt cost 10 (`bcrypt.DefaultCost`) at rest, shown once |
| Refresh tokens | High | SHA-256 hashed at rest, rotated on use by default |
| Access tokens | Medium | Short-lived (15 min by default, tenant-configurable), revocation denylist in Redis, with the records in Postgres when Redis fails |
| Encryption key (AES-256) | Critical | Loaded through `SECRET_PROVIDER`, exactly 32 bytes |
| Audit logs | High | `auth_events` is append-only (a database trigger blocks UPDATE and ad-hoc DELETE), PII-redacted |

### Attack Surface

| Vector | Mitigation |
|--------|------------|
| Brute-force login | Rate limiting (Redis-backed), account lockout, a dummy hash check for unknown users |
| Token theft (bearer) | DPoP binding, short-lived access tokens, refresh token rotation |
| Algorithm confusion (JWT) | Only RS256 and PS256 accepted, `kid` header validated |
| CSRF | Double-submit `__Host-csrf` cookie (itself SameSite=Strict) on cookie-authenticated routes; session cookies are SameSite=Lax by default (`COOKIE_SAMESITE`) |
| SSRF (webhooks) | HTTPS-only, private/loopback IP block, DNS resolution check |
| SQL injection | GORM parameterized queries, statement timeout |
| Secret leak | Gitleaks pre-commit + CI, secret-manager integration |
| Directory traversal | Path validation on file-based secret provider |
| Redirect injection | Exact-match redirect URI validation, `javascript:`/`data:` blocked |

## Security Features

| Feature | Implementation |
|---------|---------------|
| Password hashing | Argon2id by default; bcrypt (cost 12), scrypt or PBKDF2 per tenant policy. The stored format is detected first, so verification runs one algorithm family |
| Client secret hashing | Bcrypt cost 12, rotation with grace period |
| MFA backup code hashing | Bcrypt cost 10 |
| Token hashing | SHA-256 for refresh tokens and authorization codes |
| Encryption at rest | AES-256-GCM via `crypto.EncryptString` for sensitive fields |
| MFA | TOTP (RFC 6238), WebAuthn/FIDO2, backup codes |
| OAuth 2.0 hardening | PKCE: S256 only; required for public clients always and for every client while the tenant's `require_pkce` policy is on (the default). Redirect URI exact match; `nonce` required when the authorization endpoint returns an ID token |
| DPoP | RFC 9449 — access tokens bound to client key pair |
| JWT | RS256 (default) or PS256 per tenant, key rotation, `kid` header, algorithm allowlist |
| Audit logging | Append-only, PII-redacted, per-tenant isolation |
| Secret management | Pluggable (env, file, AWS, GCP, Azure, Vault) |
| TLS | Database TLS required in production; Redis TLS opt-in; `Secure` cookies required in production; HSTS header in production |

## Dependencies

We use Dependabot to monitor dependency updates. CI runs weekly vulnerability scans on go.sum. Direct dependencies are pinned; indirect dependencies are updated via `go mod tidy`.

## Acknowledgments

We appreciate the security research community. Hall of Fame contributors will be listed here with permission.
