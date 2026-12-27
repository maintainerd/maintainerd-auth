# Quick start: maintainerd-auth on your machine

Runs the released image from [Docker Hub](https://hub.docker.com/r/xreyc/maintainerd-auth)
with PostgreSQL, Redis and nginx, on HTTPS hostnames without ports. For trying it
out and for local development; production needs your own TLS and hostnames.

## Before you start

- Docker with Compose v2 ([Docker Desktop](https://docs.docker.com/get-docker/), or Docker Engine on Linux)
- `curl` and `openssl`
- Ports 80 and 443 free
- **Windows:** run the commands in [WSL2](https://learn.microsoft.com/windows/wsl/install), then
  add the hostnames line below to `C:\Windows\System32\drivers\etc\hosts` as well, because your
  browser uses that file

## 1. Set up and start

```bash
mkdir maintainerd-auth && cd maintainerd-auth
curl -fsSLO https://raw.githubusercontent.com/maintainerd/maintainerd-auth/main/examples/quickstart/setup.sh
bash setup.sh
```

`setup.sh` is the only file you download yourself. It:

1. downloads [`docker-compose.yml`](docker-compose.yml), [`.env.example`](.env.example) and
   [`nginx.conf`](nginx.conf) next to it, and copies the sample settings to `.env`;
2. generates your signing keys, encryption keys and a self-signed TLS certificate with `openssl`,
   on your machine;
3. adds this line to `/etc/hosts`, which needs your password:

   ```
   127.0.0.1 console.auth.maintainerd.local identity.auth.maintainerd.local console-api.auth.maintainerd.local identity-api.auth.maintainerd.local
   ```

4. pulls `xreyc/maintainerd-auth` and starts the stack.

To look at the files or change `.env` first, run `bash setup.sh --no-start`, then
`docker compose up -d`.

## 2. Create your tenant and admin

Open **https://console.auth.maintainerd.local/setup/tenant**. Your browser warns once about the
self-signed certificate; accept it.

| | URL |
|---|---|
| Setup wizard (start here) | https://console.auth.maintainerd.local/setup/tenant |
| Admin console | https://console.auth.maintainerd.local |
| Hosted login | https://identity.auth.maintainerd.local |
| OIDC discovery | https://identity-api.auth.maintainerd.local/.well-known/openid-configuration |

Next: [connect an app](../../docs/integration.md).

### Add a second tenant

Each further tenant has its own addresses, for example `acme.console.auth.maintainerd.local` and
`acme.identity.auth.maintainerd.local`. A hosts file has no wildcards, so add a line for each tenant
you create:

```bash
echo "127.0.0.1 acme.console.auth.maintainerd.local acme.identity.auth.maintainerd.local" | sudo tee -a /etc/hosts
```

## Everyday commands

| To | Run |
|---|---|
| Stop, keep the data | `docker compose down` |
| Start again | `docker compose up -d` |
| Read the server's log | `docker compose logs -f auth` |
| Upgrade to the newest release | `bash setup.sh` |
| Use one version | set `image: xreyc/maintainerd-auth:0.2.0` in `docker-compose.yml`, then `docker compose up -d` |
| Start over (**deletes all data**) | `docker compose down -v`, then `docker compose up -d` |

Read the [release notes](https://github.com/maintainerd/maintainerd-auth/releases) before you
upgrade. **From v0.1.0 to v0.2 you have to start over:** v0.2 does not start on a v0.1.0 database.

## If something goes wrong

| What you see | What to do |
|---|---|
| `port is already allocated` or `address already in use` | Another program uses port 80 or 443. Stop it, then run `bash setup.sh` again |
| The browser does not find the site | The hostnames are not in your hosts file; add the line above, and [one for each further tenant](#add-a-second-tenant) |
| It did not become ready | `docker compose logs auth` names the reason. After an upgrade from v0.1.0, start over |
| No email arrives | None is sent until you set up SMTP in the console. To test codes, set `MAINTAINERD_DEV_LOG_OTP=true` in `.env`, run `docker compose up -d --force-recreate auth` and read them in the log |

> For production, use your own TLS and hostnames, `APP_ENV=production`, `DB_SSLMODE=verify-full` and
> a secret manager. See the [operator runbook](../../docs/operations/operator-runbook.md) and the
> [environment variables](../../docs/contributing/environment-variables.md).
