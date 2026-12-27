<div align="left">
  <img src="https://github.com/user-attachments/assets/8ecfd8bd-e8df-4fe5-a291-bd6192c23a5d" alt="Maintainerd Auth Identity" height="70">
</div>

<br clear="left">

## Overview

The hosted sign-in app of maintainerd-auth: sign-in, sign-up, invitations, password reset, MFA, consent, and the pages where users manage their own account. Operators use the [admin console](../console/README.md) instead.

It is part of [`maintainerd-auth`](../../README.md) and ships **inside its image**: the Go server embeds the built app and serves it on port `3001`. There is no separate image or repository to deploy.

<img width="1440" alt="The hosted sign-in page" src="../../docs/images/sign-in.png" />

## Features

- **Password login** — email + password with MFA step-up support (TOTP, SMS, passkey, email OTP, backup codes)
- **Magic link login** — passwordless sign-in via email link
- **Self-registration** — public sign-up with tenant-controlled password policies
- **Invite-based registration** — signed invite URL flow with token validation
- **Forgot / reset password** — email-based password reset flow
- **TOTP — email verification step**
- **Cookie-based session auth** — no tokens in `localStorage`, no CORS in development (Vite proxy)
- **Multi-tenant** — public login is client-scoped (`/login?client_id=...`); the backend resolves the tenant from that client

---

## Run it

**To use it,** run the released image from Docker Hub with the [quick start](../../examples/quickstart/README.md), then open https://identity.auth.maintainerd.local.

**To work on it,** see [Getting started](docs/getting-started.md).

---

## Architecture

The identity app is a single-page React application with a layered architecture:

```
                   ┌───────────────────────────────────┐
                   │      Browser (SPA, Vite-served)   │
                   └─────────────────┬─────────────────┘
                                     │
               ┌─────────────────────▼─────────────────────┐
               │   Pages  →  Components (Radix + Tailwind) │
               │                       │                    │
               │                       ▼                    │
               │                     Hooks                  │
               │                 TanStack Query             │
               │   (server state, incl. tenant + session)   │
               │                       │                    │
               │                       ▼                    │
               │              Service Layer (Axios)         │
               └─────────────────────┬─────────────────────┘
                                     │  withCredentials: true
                                     ▼
                   maintainerd-auth — Public Port :8081
                                     │
                                     ▼
                         PostgreSQL · Redis · RabbitMQ
```

**Layer responsibilities:**

| Layer | Role |
|---|---|
| Pages (`src/pages/`) | Route-bound views; consume hooks, render UI |
| Components (`src/components/`) | Reusable primitives (ui, layout, form, step-up) |
| Hooks (`src/hooks/`) | TanStack Query bindings over the service layer; `useAuth`/`useTenant` read the boot queries |
| Services (`src/services/api/`) | Typed HTTP calls; the only layer that knows about Axios |
| Boot and routes (`src/app/`) | The boot queries (tenant, then session), the route table with `handle.access` and error elements |

---

## Configuration

Nothing to configure in the image: the server tells the app its API addresses at runtime (`/config.js`), from the `APP_*_HOSTNAME` [environment variables](../../docs/contributing/environment-variables.md). For a dev server on other hostnames, `.env.example` lists the optional `VITE_*` overrides.

---

## Documentation

| Document | |
|---|---|
| [Getting started](docs/getting-started.md) | Dev server, scripts, project structure |
| [Architecture](docs/architecture.md) | Layers, request lifecycle, multi-tenancy, error handling |
| [Feature list](docs/feature-list.md) | Backend features and their state in this app |
| [Accessibility](docs/accessibility.md) · [Performance](docs/performance.md) | The standards this app is held to |
| [Contributing](../../CONTRIBUTING.md) | Rules for a pull request |

---

## License

Copyright 2026 Reyco Seguma.

Licensed under the Apache License 2.0. See [LICENSE](LICENSE) for the
license terms and [NOTICE](NOTICE) for attribution.

---

<p align="center">
  <em>Built by <a href="https://github.com/xreyc">Reyco Seguma (@xreyc)</a> and the Maintainerd community.</em>
</p>
