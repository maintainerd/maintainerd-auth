# Console — what it can do

Every screen of the admin console, by menu area. What the server does behind each one is in the
[feature docs](../../../docs/features.md). Ideas and missing pieces are tickets in the
[backlog](../../../docs/planning/backlog/README.md).

The console shows only what the signed-in administrator's role allows. Changes that matter
(security settings, clients, roles, members) ask for a fresh second factor first.

| Area | Address | What you can do |
|---|---|---|
| First-run setup | `/setup/tenant`, `/setup/admin` | Create the root tenant and the first administrator. Closes itself afterwards |
| Sign-in | `/login`, `/logout` | Sign in and out through the hosted login app. The console has no login form |
| Dashboard | `/dashboard` | Counts, recent activity and lockouts of the tenant |
| Users | `/users` | Search, create, edit, suspend, delete and erase users; roles, sessions, MFA, devices, consents, linked identities and profiles; force a password change |
| Roles | `/roles` | Create and edit roles; their permissions, users and policies |
| Invitations | `/invites` | Invite by email, resend, revoke |
| Clients | `/clients` | Register applications; redirect addresses, sign-in providers, APIs and permissions, secret shown once and rotated with a grace period, token lifetimes, branding |
| Identity providers | `/providers/identity` | Connect Google, Microsoft, GitHub, SAML and others; test the connection; choose the clients that offer it |
| Registration flows | `/registration-flows` | Sign-up links with required fields and roles |
| Services and APIs | `/services`, `/apis` | Register your services, their APIs and permissions |
| Policies | `/policies` | Write allow and deny rules, see their history, attach them to services and roles |
| Workload identity | `/workload-identity` | Keyless access for CI and cloud workloads |
| Security | `/security` | Password, MFA, session, lockout, registration, threat and token settings; IP rules; signing keys (rotate, retire, mark compromised) |
| Branding | `/branding` | Themes with a live preview; email and SMS templates |
| Messaging | `/messaging` | The tenant's SMTP server and SMS provider |
| Events | `/events` | Webhooks with deliveries and replay, event types, RabbitMQ routes |
| Monitoring | `/monitoring` | Sign-in log with CSV and JSON export; audit log of administrator changes |
| Tenants | `/tenants` | Root tenant only: create, suspend and delete tenants, invite owners |
| Tenant settings | `/settings` | Name, members and ownership, rate limits, audit retention, maintenance mode |

A person's own account (password, passkeys, sessions, profile) is in the
[hosted login app](../../identity/docs/feature-list.md), not in the console.
