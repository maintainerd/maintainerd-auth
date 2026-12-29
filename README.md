<p align="center">
  <img alt="Maintainerd Auth: secure sign-in, on your own servers" src="docs/images/hero.png" width="100%">
</p>

<h1 align="center">Maintainerd Auth</h1>

<p align="center">
  An open-source identity provider you host yourself.<br>
  Sign-in, single sign-on, users, roles and API access for all your apps, in one container.
</p>

<p align="center">
  <a href="#quick-start"><strong>Quick start</strong></a> ·
  <a href="docs/integration.md"><strong>Connect your app</strong></a> ·
  <a href="docs/features.md"><strong>Features</strong></a> ·
  <a href="docs/releases/README.md"><strong>Releases</strong></a> ·
  <a href="SECURITY.md"><strong>Security</strong></a>
</p>

<p align="center">
  <a href="https://github.com/maintainerd/maintainerd-auth/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/maintainerd/maintainerd-auth?logo=github&amp;label=release&amp;color=blue"></a>
  <a href="https://github.com/maintainerd/maintainerd-auth/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/maintainerd/maintainerd-auth/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/maintainerd/maintainerd-auth/actions/workflows/security.yml"><img alt="Security" src="https://github.com/maintainerd/maintainerd-auth/actions/workflows/security.yml/badge.svg"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/maintainerd/maintainerd-auth"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/maintainerd/maintainerd-auth/badge"></a>
  <a href="https://www.bestpractices.dev/projects/14034"><img alt="OpenSSF Baseline" src="https://www.bestpractices.dev/projects/14034/baseline"></a>
  <a href="https://codecov.io/gh/maintainerd/maintainerd-auth"><img alt="Coverage" src="https://codecov.io/gh/maintainerd/maintainerd-auth/graph/badge.svg"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

---

**One image holds everything:** the Go backend, the admin console and the hosted sign-in pages, compiled into a single binary (no nginx, no sidecars). Bring your own PostgreSQL and Redis, and you have a full OAuth 2.0 / OpenID Connect provider and identity broker.

## A look inside

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Dashboard</strong><br>
      See users, apps and sign-ins at a glance.<br><br>
      <img alt="The dashboard of the admin console with counts of users, applications and sign-ins" src="docs/images/console-dashboard.png">
    </td>
    <td width="50%" valign="top">
      <strong>Everything about a user</strong><br>
      Who it is, how they sign in, and where.<br><br>
      <img alt="The page of a user with an ID card, the ways to sign in and the signed-in devices" src="docs/images/console-user.png">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Connect an app</strong><br>
      Step by step, up to the lines for your code.<br><br>
      <img alt="The first step of a new application: single page app, website, mobile app or service" src="docs/images/console-new-application.png">
    </td>
    <td width="50%" valign="top">
      <strong>Add a sign-in provider</strong><br>
      It stays off until you have tested it.<br><br>
      <img alt="The first step of a new identity provider, with Google, Microsoft, GitHub, SAML and others" src="docs/images/console-new-provider.png">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Set your security rules</strong><br>
      Passwords, MFA, lockout, sessions and more.<br><br>
      <img alt="The security settings with the password policy open" src="docs/images/console-security.png">
    </td>
    <td width="50%" valign="top">
      <strong>Make it yours</strong><br>
      Your name, logo and colors, with a live preview.<br><br>
      <img alt="The theme form with another main color and the live preview beside it" src="docs/images/console-branding.png">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Roles you can read</strong><br>
      One table shows what a role can do.<br><br>
      <img alt="The page of a role with a table of what it can read, create, update and delete" src="docs/images/console-role.png">
    </td>
    <td width="50%" valign="top">
      <strong>Sign-in page</strong><br>
      A hosted page, on desktop and phone.<br><br>
      <img alt="The hosted sign-in page with a centered form" src="docs/images/sign-in.png">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Manage people</strong><br>
      Users, roles and invitations in one place.<br><br>
      <img alt="The list of users in the console" src="docs/images/console-users.png">
    </td>
    <td width="50%" valign="top">
      <strong>Know what happened</strong><br>
      Who changed what, and if it worked.<br><br>
      <img alt="The audit log in the console" src="docs/images/console-audit-log.png">
    </td>
  </tr>
</table>

---

## Features

### Sign-in

- **Full OAuth 2.0 + OIDC** — authorization code (PKCE), client credentials, device, token exchange, PAR, CIBA, dynamic client registration, and DPoP
- **Multi-factor authentication** — TOTP, WebAuthn/passkeys, SMS OTP, email OTP, backup codes, and step-up auth
- **Federation** — broker sign-in over **OIDC, OAuth 2.0, and SAML 2.0**: Google, Microsoft, GitHub, GitLab, LinkedIn, Facebook, X (Twitter), Auth0, Cognito, any standards-compliant IdP, and maintainerd-to-maintainerd. Includes JIT provisioning, identity linking, and home-realm discovery
- **Account pages** — people manage their own profile, second factors, devices and sessions

### Access

- **Fine-grained access control** — RBAC with granular permissions, plus IAM services, APIs, policies, service-token policy bundles, and service-to-service authorization
- **Multi-tenant** — full tenant isolation, per-tenant configuration, and invite flows
- **Session management** — refresh-token rotation, family revocation, reuse detection, and concurrent-session limits
- **Closing an account** — suspend, deactivate or delete it, and its sessions, refresh tokens and token introspection end at once

### Your brand

- **Themes** — name, logo, colors, pictures and sign-in layout, with a live preview on desktop and phone, in light and dark
- **Per application** — each app can show its own logo when people sign in to it
- **Email delivery over SMTP** — with your logo and color, configured per tenant; works with any relay (SES, SendGrid, Mailgun, Postmark, Resend, or your own server all speak SMTP)

### Operations

- **JWT (RS256/PS256)** with multi-key JWKS and on-demand key rotation, compromise and retirement shared by every replica
- **Pluggable secret management** — env vars, AWS Secrets Manager / SSM, HashiCorp Vault, Azure Key Vault, GCP Secret Manager, or mounted files
- **Webhook delivery** — auth-event notifications signed with HMAC-SHA256, with replay protection
- **Audit logging** — structured auth events with retention, per-tenant isolation, and PII redaction
- **OpenTelemetry** — traces, metrics, and a Prometheus endpoint

**Not there yet:** SCIM, LDAP, acting as a SAML provider for other apps, FAPI 2.0, and an independent security audit. Each release lists its [known limits](docs/releases/README.md).

---

## Quick Start

Run the released image from [Docker Hub](https://hub.docker.com/r/xreyc/maintainerd-auth) on your machine. You need **Docker with Compose v2**, `curl` and `openssl`, and free ports 80 and 443. There is nothing to clone and nothing to build.

```bash
mkdir maintainerd-auth && cd maintainerd-auth
curl -fsSLO https://raw.githubusercontent.com/maintainerd/maintainerd-auth/main/examples/quickstart/setup.sh
bash setup.sh
```

The script downloads the Compose file, creates your keys and a local TLS certificate, adds four `.local` hostnames to `/etc/hosts` (it asks for your password), then pulls and starts maintainerd-auth, PostgreSQL, Redis and nginx.

**When it says it is running, open 👉 https://console.auth.maintainerd.local/setup/tenant** and create your first **tenant** and **admin** (accept the one-time self-signed-cert warning).

| | URL |
|---|---|
| Setup wizard — **start here** | https://console.auth.maintainerd.local/setup/tenant |
| Admin console | https://console.auth.maintainerd.local |
| Hosted login (end users) | https://identity.auth.maintainerd.local |
| OIDC discovery | https://identity-api.auth.maintainerd.local/.well-known/openid-configuration |

Stop it with `docker compose down`, and upgrade by running `bash setup.sh` again: your keys and data stay. More, such as pinning a version or Windows, is in the [quick-start guide](examples/quickstart/README.md).

> This is a **local** setup for trying it out. In production, front it with your own TLS + real hostnames, keep `APP_ENV=production` and `DB_SSLMODE=verify-full`, and source secrets from a manager. See [Environment Variables](docs/contributing/environment-variables.md).

---

## Ports

The image serves each surface on its own port so browser origins stay isolated and auth cookies are host-only.

| Port | Surface | Expose publicly? |
|------|---------|------------------|
| `3000` | Admin console SPA | To operators only — a private network or VPN |
| `3001` | Hosted login / identity SPA | Yes — end users |
| `8081` | Data plane — OAuth2/OIDC issuer + public API | Yes — where the issuer must resolve |
| `8080` | Control plane — management API | **No** — keep internal (the console reaches it in-process) |
| `8082` | Management — health checks + Prometheus `/metrics` | **No** — keep internal |

---

## Documentation

| Document | |
|----------|---|
| [**Quick-start guide**](examples/quickstart/README.md) | Local setup from the Docker Hub image: what the script does, upgrading, resetting, troubleshooting |
| [**Features**](docs/features.md) | The feature map — each links to its implementation doc (flow, files, config, security) |
| [**Integrate your app**](docs/integration.md) | Register a client, discovery and the issuer, `audience` for your API, verifying tokens, introspection, DPoP, SDKs |
| [System Overview](docs/overview.md) | Conceptual model: tenants, clients, identities, the two-plane architecture |
| [Environment Variables](docs/contributing/environment-variables.md) | Every configuration variable, with defaults |
| [**Security policy**](SECURITY.md) | How to report a vulnerability privately, supported versions, threat model |
| [**Releases**](docs/releases/README.md) | What is in each release, how it was tested, and what the security scanners found |
| [Operator Runbook](docs/operations/operator-runbook.md) | Install, first-run bootstrap, backups, and upgrades |
| [Architecture](docs/contributing/architecture.md) | System design, code layout, and data flow |
| [API Reference](docs/openapi.yaml) | OpenAPI 3.1 spec — every routed path, tested against the routers in both directions; request/response schemas for the core resources only. Served at `/openapi.json` on the internal ports 8080 and 8082 only |
| [Getting Started (contributors)](docs/contributing/getting-started.md) | Local development environment |
| [Working on the backlog](docs/contributing/working-on-the-backlog.md) | The improvement backlog, decisions, and how to close a ticket |

---

## Building from source

You only need this to work on maintainerd-auth itself. To run it, use the [released image](#quick-start).

```bash
git clone https://github.com/maintainerd/maintainerd-auth.git
cd maintainerd-auth

go test ./...                # run the test suite
go build ./cmd/server        # API-only binary (no console or hosted-login UI)
```

The two SPAs live under `web/console` and `web/identity`. The all-in-one binary embeds their built output with `go:embed` under the `embedassets` tag, so build them first (this is what the `Dockerfile` does):

```bash
(cd web && npm ci --ignore-scripts && npm run build --workspace console && npm run build --workspace identity)
rm -rf internal/webui/console internal/webui/identity
cp -r web/console/dist  internal/webui/console
cp -r web/identity/dist internal/webui/identity
go build -tags embedassets ./cmd/server
```

---

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [getting-started guide](docs/contributing/getting-started.md) before opening a pull request.

---

## License

Copyright 2026 Reyco Seguma.

Licensed under the Apache License 2.0. See [LICENSE](LICENSE) for the license terms and [NOTICE](NOTICE) for attribution.

---

<p align="center">
  <em>Built by <a href="https://github.com/xreyc">Reyco Seguma (@xreyc)</a> and the Maintainerd community.</em>
</p>
