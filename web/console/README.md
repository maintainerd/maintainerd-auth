<div align="left">
  <img src="https://github.com/user-attachments/assets/8ecfd8bd-e8df-4fe5-a291-bd6192c23a5d" alt="Maintainerd Auth Console" height="70">
</div>

<br clear="left">

## Overview

The admin console of maintainerd-auth: where operators manage tenants, users, roles, applications, identity providers, policies, branding and security settings. End users never see it; they use the [hosted sign-in app](../identity/README.md).

It is part of [`maintainerd-auth`](../../README.md) and ships **inside its image**: the Go server embeds the built app and serves it on port `3000`. There is no separate image or repository to deploy.

<img width="1440" alt="The console's dashboard" src="../../docs/images/console-dashboard.png" />

## Features

- **Multi-tenant management** — tenants, members, and tenant-scoped settings via URL-driven tenant resolution
- **Users & profiles** — full lifecycle: create, edit, status changes, role assignment, profile management
- **RBAC** — roles, permissions, and policies with assignment UIs
- **OAuth2 / OIDC clients** — confidential and public clients, redirect-URI management, token TTLs
- **Federation** — identity provider and social provider configuration
- **Security center** — password policies, session management, threat detection, IP restrictions, security headers
- **Branding** — login, email, and SMS template editors per tenant
- **Audit & analytics** — log monitoring, notifications, dashboard analytics
- **Cookie-based session auth** — no tokens in `localStorage`, no CORS in development (Vite proxy)

---

## Run it

**To use it,** run the released image from Docker Hub with the [quick start](../../examples/quickstart/README.md), then open https://console.auth.maintainerd.local.

**To work on it,** see [Getting started](docs/getting-started.md).

---

## Architecture

The console is a single-page React application with a layered architecture and strict one-way dependency flow:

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
                  maintainerd-auth — Management Port :8080
                                    │
                                    ▼
                        PostgreSQL · Redis · RabbitMQ
```

**Layer responsibilities:**

| Layer | Role |
|---|---|
| Pages (`src/pages/`) | Route-bound views; consume hooks, render UI |
| Components (`src/components/`) | Reusable primitives (ui, layout, sidebar, data-table, …) |
| Hooks (`src/hooks/`) | TanStack Query bindings over the service layer; `useAuth`/`useTenant` read the boot queries |
| Services (`src/services/api/`) | Typed HTTP calls; the only layer that knows about Axios |
| Boot and routes (`src/app/`) | The boot queries (tenant, then session), the route table with `handle.access` and error elements |

See [`docs/architecture.md`](docs/architecture.md) for the full breakdown.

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
