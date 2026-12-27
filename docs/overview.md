# Maintainerd Auth — System Overview

This is the conceptual entry point for **maintainerd-auth**. Read it before the
[feature docs](./features.md), the [architecture](./contributing/architecture.md) or the
[integration guide](./integration.md).

---

## Table of Contents

- [What it is](#what-it-is)
- [Deployment modes](#deployment-modes)
- [Ports](#ports)
- [The two web apps](#the-two-web-apps)
- [Data hierarchy](#data-hierarchy)
- [Tenants](#tenants)
- [Users and identities](#users-and-identities)
- [Identity providers](#identity-providers)
- [Clients](#clients)
- [Services, APIs, permissions and roles](#services-apis-permissions-and-roles)
- [Policies](#policies)
- [Registration flows and invites](#registration-flows-and-invites)
- [Branding and messages](#branding-and-messages)
- [Settings](#settings)
- [Tokens](#tokens)
- [Known limits](#known-limits)

---

## What it is

**Maintainerd Auth** is a self-hosted identity provider: it signs people in, issues OAuth 2.0
and OpenID Connect tokens, and manages users, roles and permissions for one or many
applications. It does the job of Keycloak, Auth0 or Amazon Cognito.

- **Multi-tenant.** One instance serves many tenants. Each has its own login address
  (`{tenant}.identity…`), users, clients, identity providers and settings.
- **One image.** The server, the admin console and the hosted login pages ship as one Docker
  image, [`xreyc/maintainerd-auth`](https://hub.docker.com/r/xreyc/maintainerd-auth). It needs
  PostgreSQL and Redis. RabbitMQ is optional.
- **Your sign-in methods.** Passwords, magic links and SMS codes, with passkeys, an authenticator app,
  SMS or email as the second factor. Google, Microsoft, GitHub, SAML and others can be connected.
- **Standalone or managed.** It runs on its own, or is driven over gRPC by the maintainerd
  platform's control plane.

To try it, follow the [quick start](../examples/quickstart/README.md).

---

## Deployment modes

**Standalone** (the default). The service runs in your own stack with its own PostgreSQL and
Redis, and depends on nothing else. The gRPC port is closed.

**Ecosystem.** In the maintainerd platform, a control plane called **maintainerd core** sets up
and drives auth over mutual-TLS gRPC. Core is not built yet; auth's side of the contract is
ready and documented in [integration/core.md](./integration/core.md). The decision and the
settings that differ are in [ADR-0006](./adr/0006-standalone-and-ecosystem-modes.md).

---

## Ports

The image opens several ports with different audiences. They share the database and Redis but
have separate routes and middleware.

| Port | Audience | What it serves |
|---|---|---|
| `:8080` | Private network | The management API the console calls |
| `:8081` | Internet | The public API: sign-in, sign-up, OAuth/OIDC, account self-service. `APP_PUBLIC_HOSTNAME` points here and is the token issuer |
| `:8082` | Private network | Health probes, Prometheus `/metrics`, `openapi.json` |
| `:3000` | Private network | The admin console |
| `:3001` | Internet | The hosted login app |
| `:50051` | Private network, mTLS | gRPC, off unless `GRPC_ENABLED` or `CONTROL_PLANE_ENABLED` is set |

Put TLS in front of them; see
[Production edge and security hardening](./operations/edge-and-security-hardening.md).

---

## The two web apps

### Console (`web/console`)

Where administrators manage tenants, users, roles, clients, identity providers, templates,
security settings and logs. The console has **no login form of its own**. It is an OAuth client
of auth itself: it sends the administrator to the hosted login app and gets the session back.

### Hosted login (`web/identity`)

Where people sign in, sign up, reset a password, approve an app and manage their own account.
Applications redirect their users here and get them back at a registered `redirect_uri`.

Both apps start with `GET /tenant?domain=<host>`: the server turns the address into a tenant and
returns what the page needs before sign-in (name, branding, password rules, sign-in options).

---

## Data hierarchy

```
TENANT  (many per instance; one of them is the root tenant)
│
├── Users                    accounts, unique inside the tenant
│   ├── user_identities      each way the user signs in (built-in, Google, SAML…)
│   ├── profiles, user_settings, user_consents
│   ├── MFA factors          TOTP, passkeys, phones, emails, backup codes
│   ├── user_sessions        signed-in browsers and devices
│   └── user_roles → Roles
├── tenant_members           users who own or administer the tenant
│
├── Services → APIs → Permissions      what can be accessed
├── Roles → Permissions, Policies      what a user may do
├── Policies                           rules for services and roles
│
├── Identity providers       the built-in one, and any you connect
├── Clients                  applications (spa, mobile, traditional, m2m)
│   ├── client_uris          redirect, logout and CORS addresses
│   ├── client_identity_providers      which providers its login page offers
│   ├── client_apis → client_permissions
│   └── client_roles         roles of a machine client
├── Workload identity federations      keyless access for CI and cloud workloads
│
├── Registration flows → Roles
├── Invites
│
├── Branding, email_templates, sms_templates
├── security_settings, ip_restriction_rules, tenant_settings
├── email_config, sms_config
├── webhook_endpoints, event_routes
└── auth_events, management_audit_log
```

---

## Tenants

A **tenant** is an isolated user pool with its own configuration, like a Keycloak realm or a
Cognito user pool. Nothing is shared between two tenants: a role, a client or a user of one is
"not found" to the other.

Exactly one tenant is the **root tenant** (`is_system = true`). First-run setup creates it. It
belongs to the team that runs the instance, can never be deleted or suspended, and is closed to
public sign-up by default. Its administrators create the other tenants and can manage them.

A new tenant starts `pending` and becomes `active` when its first owner accepts the invitation.
Its members are an **owner** (one), **admins** and **members**, all with accounts in that tenant.

A tenant's name is its address: `acme` signs in at `acme.identity.example.com`. More in
[Multi-Tenancy](./features/multi-tenancy.md).

---

## Users and identities

A **user** belongs to one tenant. The same person in two tenants has two accounts. A user signs
in with an email address. The username is optional: it is derived from the email when nobody
picks one, and it may be the account's own email address.

A **user identity** is one way that user signs in: the built-in provider, or an outside one such
as Google. Its `sub` is the subject in the tokens apps receive. A user can link several.

---

## Identity providers

An **identity provider** says where a sign-in happens.

- **Built-in** (`maintainerd`). Auth checks the password, code and second factor itself. Every tenant
  has it.
- **Connected.** Cognito, Auth0, Google, Microsoft, GitLab, LinkedIn, GitHub, Facebook,
  X/Twitter, another maintainerd instance, or any SAML 2.0 provider. The outside provider checks
  the person; auth keeps the account, roles and permissions, and issues its own tokens.

An unknown person is created on first sign-in only when the provider allows it. An email that
already has an account is never merged silently: its owner has to confirm. More in
[Federation](./features/federation.md).

---

## Clients

A **client** is an application registered in a tenant.

| Type | Use |
|---|---|
| `spa` | Single-page app in the browser (public, PKCE, no secret) |
| `mobile` | Native app (public, PKCE, no secret) |
| `traditional` | Server-rendered web app (confidential) |
| `m2m` | Machine to machine (`client_credentials`) |

A client lists its exact redirect addresses, the identity providers its login page offers, the
APIs it may call, and overrides such as token lifetimes. Two system clients, the console and the
hosted login app, are created with each tenant. More in [Clients](./features/clients.md).

---

## Services, APIs, permissions and roles

```
Service     a product or microservice
  └── API          one protected surface; its identifier is the token audience
        └── Permission    one operation, such as order:read
```

A **role** is a set of permissions given to users (or to machine clients). Two roles come with
each tenant: `registered`, which every new user gets, and `super-admin`. An administrator can
only grant permissions they hold themselves.

---

## Policies

A **policy** is a JSON document of allow and deny rules, like an AWS IAM policy. It is attached
to a service or a role. A service asks `POST /authorize` "may this caller do this on that
resource?", or downloads its rules and decides locally. Deny always wins, and anything not
allowed is denied. More in [IAM & Authorization](./features/iam-authorization.md).

---

## Registration flows and invites

A **registration flow** is a named sign-up link for one client. It can require extra fields,
require email verification, and give roles to whoever signs up through it.

An **invite** is an emailed link for one address. It may use a registration flow, and it works
even when public sign-up is closed. More in
[Registration & Invites](./features/registration-and-invites.md).

---

## Branding and messages

A **branding theme** sets the logo, colours, fonts and layout of the console and the hosted
pages. A tenant has one active theme, and a client can have its own. The **email and SMS
templates** hold the wording of each message auth sends. More in
[Branding & Templates](./features/branding-and-templates.md).

---

## Settings

| Settings | What they decide |
|---|---|
| Security | Password rules, MFA, sessions, lockout, registration, threat detection, token options |
| IP rules | Addresses that may or may not sign in |
| Tenant | Rate limits, audit retention, maintenance mode |
| Email and SMS | The tenant's own SMTP server and SMS provider. Without them the root tenant's are used |
| Webhooks and event routes | Which changes are sent to your own systems |

All of them are per tenant and changed in the console or the management API. What belongs to the
whole deployment is an [environment variable](./contributing/environment-variables.md).

---

## Tokens

| Token | Default lifetime | Form |
|---|---|---|
| Access token | 15 minutes | Signed JWT |
| ID token | 1 hour | Signed JWT |
| Refresh token | 30 days, never past its session | Random string stored as a hash for apps; a signed JWT for auth's own two web apps. Replaced on every use |

Tokens are signed with RS256, or PS256 if the tenant chooses it. Every token's `iss` is
`APP_PUBLIC_HOSTNAME`, the same for all tenants; `tenant_id` says which tenant it belongs to.
The public keys are at `/.well-known/jwks.json`. The first signing key comes from the
environment; later ones are created by rotation and kept encrypted in the database.

How to check a token in your own API is in
[integration.md](./integration.md#5-verify-tokens-in-your-api). How keys rotate is in
[Cryptography & Keys](./features/cryptography-and-keys.md).

---

## Known limits

- FAPI 2.0, mutual-TLS client authentication and signed request objects (JAR) are not
  supported. See [conformance](./operations/conformance.md#expected-failures).
- There is no LDAP or SCIM connector.
- SMS from a tenant's own settings works with Twilio. SNS and Vonage are not fully wired
  ([details](./features/email-and-sms.md#sms-provider-gaps)).
- Sign-up CAPTCHA is not available in the hosted pages yet.

Open work is in the [backlog](./planning/backlog/README.md).
