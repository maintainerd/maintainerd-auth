# Contributing to Maintainerd Auth

Thanks for contributing! This document covers the basics.

## DCO

All contributions are accepted under the Apache-2.0 license. You certify you have the right to submit your contribution by including a `Signed-off-by:` line in your commits (`git commit -s`).

## Branch & commit conventions

- Branch from `main` with a descriptive branch name (e.g. `feat/oauth-pkce`, `fix/login-timeout`).
- Use [conventional commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `chore:`, `test:`, `perf:`).
- Keep commits small and focused — one logical change per commit.

## Quality gates

Before opening a PR, run:

```bash
gofmt -l .              # prints nothing when all is formatted
go build ./...
go test ./... -race
golangci-lint run
go mod tidy
```

CI blocks merge if any of these fail.

## Running the stack locally

The [quick start](examples/quickstart/README.md) runs the released image from Docker Hub. To run your own changes, follow [Getting started](docs/contributing/getting-started.md), or use the `maintainerd-dev/` Docker Compose environment, which reloads the server and both web apps as you edit:

```bash
cd ../maintainerd-dev
./maintainerd up --profile=auth -d
```

## Testing

See [docs/contributing/testing.md](docs/contributing/testing.md) for test conventions, mock patterns, and tier placement.

## Database migrations

See [docs/contributing/database-migrations.md](docs/contributing/database-migrations.md). Released migrations are frozen: a schema change is a new forward migration, and CI fails when an old one is edited.

## Getting help

Open an issue or start a discussion on the [GitHub repository](https://github.com/maintainerd/maintainerd-auth).
