# PLT-033: The dev compose stack publishes Postgres, Redis, RabbitMQ and gRPC on every host interface with a fixed shared password

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in config) |
| Mode | Both |
| Component | `../maintainerd-dev/docker-compose.yml` |
| Standard | CIS Docker Benchmark 5.13 (bind incoming container traffic to a specific host interface) |
| Found | Re-audit 2026-11-28 |

## Summary
The developer stack maps container ports as `"HOST:CONTAINER"` with no bind address, so Docker listens on `0.0.0.0` (and publishes through its own iptables rules, past most host firewalls). The datastores use the same well-known password. On a laptop on shared Wi-Fi or a cloud dev VM, anyone on the network can reach the dev database, Redis (sessions, JTI denylist, rate-limit state) and the gRPC control plane.

## Evidence
`../maintainerd-dev/docker-compose.yml`:
- `:70-74` `postgres-db` (`image: postgres:17`) `ports: - "5433:5432"`, `POSTGRES_USER: devuser`, `POSTGRES_PASSWORD: Pass123`.
- `:90-92` `redis-db` (`image: redis:7`) `ports: - "6379:6379"`, `command: ["redis-server", "--requirepass", "Pass123"]`.
- `:104-108` `rabbitmq` (`image: rabbitmq:3-management`) `ports: - "5672:5672"`, `RABBITMQ_DEFAULT_USER: devuser`.
- `:136-139` and `:322-325` backend services `ports: - "50051:50051"` (comment: "exposed for host tooling such as grpcurl").
- Images are tag-only (`postgres:17`, `redis:7`, `rabbitmq:3-management`), not digest-pinned.

## Impact / failure scenario
A developer running the stack on a shared network exposes a database that holds real-looking test users, signing keys (when the DB-backed key path is used) and encrypted secrets, protected only by `Pass123`. Redis access allows clearing rate limits and the JTI denylist on that dev instance.

## Root cause
Compose port mappings default to all interfaces; the stack was written for a single-user machine.

## Recommended fix
Keeps the same host ports, so every documented `psql -p 5433`, `redis-cli`, `grpcurl localhost:50051` workflow is unchanged:
- Prefix each mapping with the loopback address: `"127.0.0.1:5433:5432"`, `"127.0.0.1:6379:6379"`, `"127.0.0.1:5672:5672"`, `"127.0.0.1:50051:50051"`. Keep nginx `80`/`443` as they are if LAN access to the UIs is wanted.
- Optionally read the dev passwords from the env-sample file so they are not the same literal everywhere.

## Acceptance criteria
- [ ] `docker compose --profile auth up` followed by `ss -ltn` shows 5433, 6379, 5672 and 50051 bound to `127.0.0.1` only.
- [ ] Local tooling commands in `../maintainerd-dev/README.md` still work unchanged.

## Tests to add
- None in Go. A `docker compose config` check in the dev repo's CI (if any) that fails on a datastore port mapping without a bind address.

## Related
- PLT-005 (`TRUST_ALL_PROXIES=true` in the dev sample), PLT-026 (workspace sensitive-file hygiene).

## Fix 2026-11-28
- `../maintainerd-dev/docker-compose.yml`: `postgres-db` `127.0.0.1:5433:5432`, `redis-db` `127.0.0.1:6379:6379`, `rabbitmq` `127.0.0.1:5672:5672`, and both backend gRPC mappings `127.0.0.1:50051:50051`. Host ports are unchanged, so `psql -p 5433`, `redis-cli`, `grpcurl localhost:50051` keep working. nginx 80/443 and core 9080/9081 left as they were.
- Not committed in the dev repo (the fixer's sandbox only allows git in its own worktree); the lead needs to commit it.
- Not done: dev passwords from the env sample, digest-pinned datastore images. Not verified with `docker compose up` / `ss -ltn`.
