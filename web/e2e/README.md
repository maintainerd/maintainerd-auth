# Browser e2e (Playwright)

One Playwright setup for both frontends (UIX-019, UIX-118): the console and the
hosted login, in Chromium, against the real stack. CI runs it as the
**Playwright** job in `.github/workflows/ci.yml`.

## The stack

`scripts/stack.sh` builds and runs what the release image runs: the Go binary
with both SPAs embedded (`-tags embedassets`), configured as
`tests/integration/harness` configures the Go e2e tier (development mode,
throwaway keys, the loopback proxy trusted). `scripts/tls-proxy.mjs` puts a TLS
edge in front of it, as nginx does in `examples/quickstart`, because the
backend builds every frontend URL as `https://`.

| Origin | What |
|---|---|
| `https://console.e2e.localhost:4000` | console |
| `https://identity.e2e.localhost:4001` | hosted login |
| `https://rp.e2e.localhost:4002` | a static page standing in for a relying party |
| `https://<tenant>.console.e2e.localhost:4000` | a regular tenant's console |

Chromium resolves `*.localhost` to loopback by itself. The certificate is
self-signed and throwaway; the suite ignores HTTPS errors.

`global-setup.ts` seeds the stack through its APIs only: first-run setup with
`SETUP_BOOTSTRAP_TOKEN` in `X-Setup-Token`, then an admin who signs in with TOTP
(management writes need `acr=2`) creates one user per spec, the relying-party
clients and a suspended tenant. It needs an **empty database**.

## Run it locally

Postgres 17 and Redis 7 must be running (`DB_*` and `REDIS_ADDR` override the
defaults `127.0.0.1:5432`, user/password/database `maintainerd`, and
`127.0.0.1:6379`).

```bash
cd web/e2e
npm ci && npm ci --prefix ..     # the web/ workspace: both SPAs and web/platform
npx playwright install chromium
npm run stack:build          # both SPAs + the binary, into .stack/
npx playwright test          # starts the binary and the TLS edge itself
```

The first-run wizard needs an instance nobody has set up, so it runs on its own
database (`tests/first-run`):

```bash
createdb maintainerd_first_run
npx playwright test --config playwright.first-run.config.ts
```

Drop and recreate the database before each run. On failure, `npx playwright
show-report` and the traces in `test-results/` show what happened.

## Writing specs

- Query by role and label, never by CSS. No fixed sleeps: wait for a URL, a
  role or a response.
- One seeded user per spec (`lib/seed.ts`), so specs run in any order and in
  parallel. Each test acts from its own client IP (`lib/test.ts`), because the
  login routes budget per IP.
- TOTP codes come from the enrolled secret (`lib/totp.ts`), never the same step
  twice for one user.
- SMS codes come from the server's log. No SMS provider is configured, so the
  development build logs each login code it could not deliver
  (`MAINTAINERD_DEV_LOG_OTP=true`, set by `scripts/stack.sh`, which also writes
  the log to `.stack/server.log`); `lib/sms.ts` reads it.
- Email goes to a local SMTP sink (`scripts/smtp-sink.mjs`, the third
  `webServer` of `playwright.config.ts`, port 4025), which keeps each message
  as a file in `.stack/mail/`. A spec points the system tenant's email delivery
  at it with `useMailSink(operator)` and reads what a user's mailbox holds with
  `mailbox(address)` (`lib/qa/mail.ts`): reset, magic-link, verification and
  invitation mails. No provider is ever called (development mode lets the
  backend dial loopback and send without TLS).
- Social sign-in has no upstream IdP: the backend's IdP client refuses loopback
  addresses, so `tests/identity/social-mfa.spec.ts` answers the broker leg with
  `page.route` in the shapes the backend sends, and asserts what the SPA does.

## QA areas and reports

The case-by-case QA effort ([docs/qa](../../docs/qa/README.md): inventory,
taxonomy, checklists, reports) adds its specs here, one folder per area:
`tests/console/<area>/` and `tests/identity/<area>/`. `tests/console/users/`
is the reference area. A lane adds its folder and touches no shared file.

Area specs import `test` from `lib/qa/fixtures`, not `lib/test`. Its fixtures
seed through the management API, so each test makes its own data:

- `operator`: a seeding super-admin per parallel worker, from the pool
  `global-setup.ts` creates (`QA_OPERATORS`). It is signed in with TOTP, at
  acr=2, and renewed inside the step-up window.
- `admin`: a fresh super-admin with TOTP.
- `lesserUser`: a fresh user whose role holds only `user:read`.
- `seedUser` and `readyUser`: a user as an admin creates one, and one who has
  already signed in.
- `otherTenant`: a second tenant with one user in it.

The case helpers are:

- `lib/qa/writes`: `expectExactlyOneWrite`, `expectNoWrite`, `rapidClick`.
- `lib/qa/a11y`: `expectAccessible`, which runs axe with the WCAG 2.1 A/AA
  rules.
- `lib/qa/i18n`: `expectNoRawTranslationKeys`.
- `knownBug(ticket, summary)` in `lib/qa/fixtures`: for a case that fails on
  a filed ticket.

```bash
npm run typecheck && npm run lint   # tsc and ESLint (no sleeps, no .only)
npm run qa:report                   # full run → docs/qa/reports/<date>/
npm run qa:report -- tests/console/users
```

`qa:report` writes the Playwright HTML report and `summary.json` and
`summary.md` to `docs/qa/reports/<date>/`. These give pass, known-bug, fail and
flaky counts per area, with ticket links. Set `QA_REPORT_DATE=YYYY-MM-DD` to
choose the folder. It needs an empty database like any run.
