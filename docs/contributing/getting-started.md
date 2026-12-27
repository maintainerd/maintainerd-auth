# Getting started

How to run, change and test maintainerd-auth from source. **To just use it, you need none of this:**
the [quick start](../../examples/quickstart/README.md) runs the released image from Docker Hub.

## What is in the repository

One repository holds everything the image contains:

| Folder | What |
|---|---|
| `cmd/server` | The entry point |
| `internal/` | The Go server, one package per domain (`authn`, `oauth`, `user`, …), with shared code in `internal/platform` |
| `web/console` | The admin console (React) |
| `web/identity` | The hosted sign-in and account pages (React) |
| `web/platform` | Code both web apps share |
| `web/e2e` | Browser tests (Playwright) |
| `proto`, `api` | gRPC definitions and the generated Go module |
| `tests/` | Architecture, integration, end-to-end, conformance and load tests |
| `examples/quickstart` | The local setup that uses the released image |

[Architecture](architecture.md) and [Code structure](code-structure.md) explain how the server is built.

## What you need

| Tool | Version | For |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.26+ | The server |
| [Docker](https://docs.docker.com/get-docker/) | 24+, with Compose v2 | PostgreSQL and Redis, integration tests |
| [Node.js](https://nodejs.org/) | 22 | The web apps |
| [OpenSSL](https://www.openssl.org/) | any | Generating keys |
| [buf](https://buf.build/docs/installation/) | see `make proto-tools` | Only when you change a `.proto` file |

On Windows, use [WSL2](https://learn.microsoft.com/windows/wsl/).

## Get the code

Fork the repository on GitHub, then:

```bash
git clone https://github.com/<your-username>/maintainerd-auth.git
cd maintainerd-auth
git remote add upstream https://github.com/maintainerd/maintainerd-auth.git
```

## Run the server

**1. Start PostgreSQL and Redis:**

```bash
docker run -d --name auth-db -p 5432:5432 \
  -e POSTGRES_USER=maintainerd -e POSTGRES_PASSWORD=change-me -e POSTGRES_DB=maintainerd postgres:17-alpine
docker run -d --name auth-redis -p 6379:6379 redis:7-alpine
```

**2. Create your `.env`** from the quick start's sample, point it at `localhost`, and add keys:

```bash
sed -e 's/^DB_HOST=.*/DB_HOST=localhost/' -e 's/^REDIS_ADDR=.*/REDIS_ADDR=localhost:6379/' \
  examples/quickstart/.env.example > .env
./scripts/generate-jwt-keys.sh
cat keys/jwt_env_vars.txt >> .env
```

`.env` and `keys/` are ignored by git. Every setting is in [Environment variables](environment-variables.md).

**3. Run it.** The database schema is created at startup.

```bash
make run
curl http://localhost:8080/readyz
# {"status":"ready", ... "database":"ok","redis":"ok","jwks":"ok"}
```

This serves the APIs only: `8080` is the control plane, `8081` the public API, `8082` health and metrics.

## Run the web apps

Both apps are one npm workspace, so install once, in `web/`:

```bash
cd web && npm ci
```

| To | Do |
|---|---|
| See your change in the real thing: the server with both apps built in, as the image has it | `cd web/e2e && npm run stack:build`, then run the browser tests ([web/e2e](../../web/e2e/README.md)) |
| Build the image yourself | `docker build -t maintainerd-auth:dev .`, then set that name as the `image` in the quick start's `docker-compose.yml` |
| Edit with live reload | The `maintainerd-dev/` Docker Compose environment runs the server, both dev servers and nginx together |

`npm run dev` in `web/console` or `web/identity` starts one dev server on its own. It forwards API
calls to `console-api.auth.maintainerd.local` and `identity-api.auth.maintainerd.local`, the hostnames
of the quick start, so start that first. You can work on pages that need no sign-in this way; signing in
goes through the registered hostnames, which is what `maintainerd-dev/` is for.

## Before you open a pull request

```bash
gofmt -l .                       # prints nothing
go vet ./... && golangci-lint run
go test ./...                    # includes the architecture tests
make test-integration            # needs Docker
(cd web/console  && npm run lint && npm test && npm run build)
(cd web/identity && npm run lint && npm test && npm run build)
```

Then branch from `main`, use [conventional commits](https://www.conventionalcommits.org/) signed off with
`git commit -s`, push, and open a pull request against `maintainerd/maintainerd-auth:main`.
[CONTRIBUTING.md](../../CONTRIBUTING.md) has the rules, [Testing](testing.md) says which test belongs
where, and a schema change is always a [new migration](database-migrations.md).
