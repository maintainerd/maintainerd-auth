# Security Policy

Maintainerd Auth signs people in and issues the tokens other apps trust, so a flaw here reaches everything behind it.
This page says how to report one, what happens next, and what the project already defends against.

- [Supported versions](#supported-versions)
- [Report a vulnerability](#report-a-vulnerability)
- [What is in scope](#what-is-in-scope)
- [What happens after you report](#what-happens-after-you-report)
- [Safe harbor](#safe-harbor)
- [Hear about security fixes](#hear-about-security-fixes)
- [What each release was tested for](#what-each-release-was-tested-for)
- [Verify what you downloaded](#verify-what-you-downloaded)
- [Your part as an operator](#your-part-as-an-operator)
- [Known limits](#known-limits)
- [Threat model](#threat-model)
- [Security features](#security-features)
- [How the code is checked](#how-the-code-is-checked)

## Supported Versions

| Version | Supported |
| ------- | ------------------ |
| Latest `0.2.x` | ✅ Gets security fixes |
| Older `0.2.x` | ⬆️ Update to the latest `0.2.x`; fixes are not backported |
| 0.1.x and older | ❌ Not supported: move to the latest `0.2.x` (it needs a new database) |

There is no 1.0 release yet. Until there is, a security fix is released as the next `0.2.x`.

## Report a Vulnerability

**Do not open a public issue.** Report it privately on GitHub with
[**Report a vulnerability**](https://github.com/maintainerd/maintainerd-auth/security/advisories/new). Only you and
the maintainers can see the report, and the conversation about it stays there.

If you are not sure whether something is a security problem, report it privately anyway. We can always make it public
later. Normal bugs and questions belong in a [public issue](https://github.com/maintainerd/maintainerd-auth/issues).

One problem per report, please, with:

- the version or image tag, and how it is deployed
- the settings that matter: the client type, the grant, the tenant policy, the flags you changed
- the steps to reproduce, or a proof of concept
- what an attacker gains, and what they need to have first (nothing, an account, an admin role)
- a fix or workaround, if you have one

**Remove real secrets first.** Replace tokens, keys, passwords and personal data with made-up values.

Reports found with a scanner or an AI tool are welcome once **you** have reproduced the problem on a running copy.
Raw tool output without a working case is closed.

## What Is in Scope

Everything released from this repository: the server, the console and hosted login apps, the container image, the
quickstart, and the Go and gRPC API definitions. For an identity provider, these matter most:

- signing in as someone else, or getting past a password, a second factor or a lockout
- reading or changing another tenant's data
- gaining a role or permission you were not given
- forging, stealing or replaying a token, an authorization code or a session
- a sign-in response sent to an address that was not registered
- secrets, keys, passwords or personal data shown in a response, a log, an event or an error
- telling whether an account exists, where the product says it does not reveal that
- making the server call addresses it should refuse, injection, and script running in the console or the login pages
- one small request that takes the service down

**Out of scope**

- Something only an administrator can do with the permissions they were given, such as choosing a weak password policy
- An installation that ignores the documented setup: the internal ports open to the internet, TLS turned off, the
  sample secrets of the quickstart used in production
- Flooding the service with traffic, social engineering, and physical access
- A missing header, a version number or a weak setting with no way shown to use it
- A known vulnerability in a dependency, unless you can show that it is reachable here. Otherwise a public issue is
  fine: the scans below normally report it too
- Other people's installations. **Test on your own copy**, which the
  [quickstart](examples/quickstart/README.md) starts in a few minutes. Please do not attack the public
  demo: other people are using it

## What Happens After You Report

| Step | When we aim for it |
|------|--------------------|
| We confirm that we have read your report | within 48 hours |
| We tell you whether we could reproduce it, and how severe we think it is | within 5 business days |
| Fix for a **critical** problem ([CVSS](https://www.first.org/cvss/) 9.0 to 10) | within 7 days |
| Fix for a **high** problem (7.0 to 8.9) | within 30 days |
| Fix for a **medium** or **low** problem (below 7.0) | within 90 days, often in the next release |

These are goals of a small open source project, not a contract. If one slips, we say so in the report.

1. We work on the fix with you in the private report, and you are welcome to test it.
2. We release the fixed version.
3. We publish a [security advisory](https://github.com/maintainerd/maintainerd-auth/security/advisories) with the
   affected versions, the fix and any workaround, and ask GitHub for a CVE number when the problem qualifies.
4. We name you in the advisory, unless you would rather not be named.

Please keep the details private until the fix is out. If 90 days pass without one, you are free to publish; tell us the
date so that we can warn users. If the problem is already being used in attacks, tell us and we will publish a
workaround as soon as there is one, even before the fix.

There is no paid bug bounty.

## Safe Harbor

If you act in good faith and follow this page, we consider your research authorized, and we will not take or support
legal action against you for it. Good faith means: test on systems that are yours, touch no more data than you need
to show the problem, do not keep or share other people's data, and give us time to fix it before you publish. We cannot
speak for the owners of other installations.

## Hear About Security Fixes

On the [repository page](https://github.com/maintainerd/maintainerd-auth), choose **Watch → Custom → Security alerts**
and **Releases**. Security fixes are also listed in the [changelog](CHANGELOG.md) and in the notes of the release.

## What Each Release Was Tested For

Every release comes with two reports, so that you can judge it yourself:

| Release | Test report | Security report |
|---|---|---|
| v0.2.4 | [Every scenario with its steps, result and status](docs/releases/v0.2.4/test-report.md) | [What the scanners found and what happened with it](docs/releases/v0.2.4/security-report.md) |
| v0.2.3 | [Every scenario with its steps, result and status](docs/releases/v0.2.3/test-report.md) | [What the scanners found and what happened with it](docs/releases/v0.2.3/security-report.md) |
| v0.2.2 | [Every scenario with its steps, result and status](docs/releases/v0.2.2/test-report.md) | [What the scanners found and what happened with it](docs/releases/v0.2.2/security-report.md) |
| v0.2.1 | [Every scenario with its steps, result and status](docs/releases/v0.2.1/test-report.md) | [What the scanners found and what happened with it](docs/releases/v0.2.1/security-report.md) |

The problems that testing found were fixed and tested again before the release; the [changelog](CHANGELOG.md) lists
them. What was not tested is listed as "Not tested". The tests were made by the maintainer with an AI assistant, not by
an outside auditor.

All [test cases](docs/qa/test-cases.md) are kept under the release in which each passed for the first time. The list
only grows, and all of it is tested again for the next release. What a release must have before it can be published is
in [Releases](docs/releases/README.md).

## Verify What You Downloaded

Releases are built by GitHub Actions and signed there without a stored key
([Sigstore](https://www.sigstore.dev/)). The image also carries build provenance and an SBOM.

```bash
cosign verify xreyc/maintainerd-auth:latest \
  --certificate-identity-regexp '^https://github.com/maintainerd/maintainerd-auth/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Your Part as an Operator

The defaults are meant for production, but part of the protection is yours:

- Update to the latest `0.2.x` soon after it is released.
- Expose only the hosted login and port 8081. Keep 8080, 8082, 50051 and the console on a private network.
- Use your own signing keys and secrets, from a secret manager, and rotate them.
- Terminate TLS in front of the service and set `TRUSTED_PROXY_CIDRS`.
- Require a second factor for administrators.
- Back up the database and test the restore.

The details are in [Production hardening](docs/operations/edge-and-security-hardening.md), the
[operator runbook](docs/operations/operator-runbook.md) and
[Backup and restore](docs/operations/backup-and-restore.md). If your signing key leaks, follow
[Cryptography and keys](docs/features/cryptography-and-keys.md).

## Known Limits

So that you can judge for yourself:

- No independent company has audited the code or tested it for weaknesses yet.
- It is not certified by the OpenID Foundation. [Conformance](docs/operations/conformance.md) lists what is
  implemented and what is not, such as mTLS client authentication and signed request objects.
- It is before 1.0, maintained by a small team.

## Threat Model

### Trust Boundaries

| Boundary | Description |
|----------|-------------|
| Public internet → Data plane port (8081) | Untrusted — OAuth2/OIDC issuer and public API; all inputs validated |
| Internal network → Control plane port (8080) | Semi-trusted — management API; `/api/v1` requires a token minted for the management client. Keep it off the internet |
| Internal network → Management port (8082) | Trusted network only — **unauthenticated** health probes, Prometheus `/metrics` and `/openapi.json`. Never expose it |
| Service mesh → gRPC port (50051) | Off unless `CONTROL_PLANE_ENABLED=true`; both sides must show a certificate (mTLS), and there is no switch that turns that off |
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
| MFA | TOTP (RFC 6238), WebAuthn/FIDO2 passkeys, codes by SMS and email, backup codes. Sensitive changes ask for the second factor again |
| OAuth 2.0 hardening | PKCE: S256 only; required for public clients always and for every client while the tenant's `require_pkce` policy is on (the default). Redirect URI exact match; `nonce` required when the authorization endpoint returns an ID token |
| DPoP | RFC 9449 — access tokens bound to client key pair |
| JWT | RS256 (default) or PS256 per tenant, key rotation, `kid` header, algorithm allowlist |
| Audit logging | Append-only, PII-redacted, per-tenant isolation |
| Secret management | Pluggable (env, file, AWS, GCP, Azure, Vault) |
| TLS | Database TLS required in production; Redis TLS opt-in; `Secure` cookies required in production; HSTS header in production |

## How the Code Is Checked

| Check | When |
|-------|------|
| CodeQL (Go and TypeScript), Semgrep, Gitleaks, `govulncheck` | every pull request, and every day |
| gosec, Trivy on the container image, `npm audit` for what ships | every pull request |
| OWASP ZAP and the OpenID Foundation conformance suite, both against a running copy | every night |
| OpenSSF Scorecard | every week |
| Dependabot for Go modules, web packages, container images and GitHub Actions | every week |
| Scenarios by hand in the browser, from the first setup to the deletion of a company | every release |
| The attack suite in `tests/integration/attack_*_test.go`, replaying the attacks behind known CVEs of comparable products | every pull request |
| `cve-watch` — flags a newly published CVE of an identity product or library that falls into no known attack class, for review | every week |

GitHub Actions are pinned to a commit, and `main` only takes a change after CI has passed.

## Security Self-Audit

Because an independent audit is beyond the project's means right now, we audit
the server ourselves and publish the result so anyone can check it. We attacked
our own build with the attacks behind the known CVEs of comparable identity
servers and login libraries, grouped them into attack classes, and recorded —
for each class — what we do about it and a test that proves it. We do not claim
to be "CVE compliant" or free of vulnerabilities; we claim that each known class
of attack is prevented, fixed, or does not apply to what we ship, with evidence
you can run.

The full report lives in [`docs/security/`](docs/security/README.md):

- [Overview](docs/security/README.md) — what the audit is, how the CVE list was built, what it fixed, and the features not in scope.
- Feature reports — [OAuth/OIDC](docs/security/features/oauth.md), [Tokens](docs/security/features/jwt.md), [SAML](docs/security/features/saml.md), [Federation](docs/security/features/federation.md), [MFA & passkeys](docs/security/features/mfa.md), [Passwords & recovery](docs/security/features/password.md), [Sessions](docs/security/features/session.md), [Permissions & tenants](docs/security/features/authorization.md), [Registration](docs/security/features/accounts.md), [Web & input](docs/security/features/web.md), [Platform](docs/security/features/platform.md).
- [Standards mapping](docs/security/standards.md) — OWASP ASVS 5.0, OWASP API Security Top 10, RFC 9700, RFC 8725, NIST SP 800-63B, CWE Top 25.
- [How the CVE list was built](docs/security/cve-method.md), with the [reproducible scripts](docs/security/method/README.md).

## Acknowledgments

Thank you to everyone who reports a problem privately. You are named here, with your permission.
