# PLT-036: Readiness probes have no timeout of their own, gRPC health flips to NOT_SERVING only after HTTP has drained, and HTTP servers have no ReadHeaderTimeout

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/health.go`, `internal/server/grpc.go`, `cmd/server/bootstrap.go`, `internal/server/rest.go` |
| Standard | Kubernetes probe semantics; gRPC health checking protocol; Go `net/http` Slowloris guidance (`ReadHeaderTimeout`) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Three availability defects at the edges of the process:
- `/readyz` pings Postgres and Redis with the request context, bounded only by the 60 s handler timeout. A hung database makes the probe hang past the kubelet's timeout instead of answering 503 quickly.
- On SIGTERM, `/readyz` goes 503 at once, but gRPC health turns `NOT_SERVING` only after all HTTP servers have shut down, so gRPC clients (core) keep routing new calls to a draining replica for up to 30 s.
- HTTP servers set no `ReadHeaderTimeout` or `MaxHeaderBytes`.

## Evidence
- Probe pings use `r.Context()` (`internal/server/health.go:70-86`); the only bound is `TimeoutMiddleware` at 60 s (`internal/server/router.go:378`).
- Shutdown order: HTTP shutdown, then cancel gRPC (`cmd/server/bootstrap.go:133-134`); `NOT_SERVING` is set inside the gRPC stop path (`internal/server/grpc.go:110-129`).
- `newHTTPServer` sets `ReadTimeout`, `WriteTimeout` and `IdleTimeout` only (`internal/server/rest.go:41-49`).

## Impact / failure scenario
Slow failover during database incidents, and errors on core's calls during every rolling deploy.

## Root cause
Readiness and drain were built for HTTP first, and gRPC was added later.

## Recommended fix
- Ping each dependency with `context.WithTimeout(r.Context(), 2*time.Second)`, in the HTTP probe and in `grpcOverallHealthStatus`.
- In `beginDrain`, set gRPC health to `NOT_SERVING` at the same moment `/readyz` turns 503, before `SHUTDOWN_DELAY_SECONDS`.
- Set `ReadHeaderTimeout: 5 * time.Second` and `MaxHeaderBytes: 1 << 20`.

## Acceptance criteria
- [ ] With a database that accepts connections but never answers, `/readyz` returns 503 within 3 s.
- [ ] After SIGTERM, gRPC health is `NOT_SERVING` before any listener closes.

## Tests to add
- `internal/server/health_test.go` with a blocking pinger; `internal/server/health_grpc_ready_test.go` for the drain order.

## Related
PLT-021, PLT-029, PLT-031. ADR-0006 §3.

## Fix 2026-12-07
- `internal/server/health.go`: one readiness check, every dependency included, is bounded by `probeTimeout` (2 s). `probe` gives up when the deadline passes even if the check ignores its context (go-redis honours only its own socket timeouts). `/readyz` and `grpcOverallHealthStatus` both use it.
- Drain order: `serveGRPC` registers its health server (`watchDrain`); `beginDrain` calls `health.Server.Shutdown()` on every registered server at the moment `/readyz` turns 503, before `SHUTDOWN_DELAY_SECONDS` and before any listener closes. `Shutdown` also stops the periodic refresh from flipping it back. A gRPC server that starts after the drain began is NOT_SERVING at once.
- `newHTTPServer` sets `ReadHeaderTimeout: 5s` and `MaxHeaderBytes: 1 MiB`.
- Tests (`internal/server/health_probe_timeout_test.go`): `TestReadinessProbes_AreBoundedByTheirTimeout` (a database ping that never answers and a Redis that accepts and never replies: 503 and NOT_SERVING in under 3 s), `TestBeginDrain_FlipsGRPCHealthBeforeListenersClose` (health turns NOT_SERVING over a live connection during the drain delay), `TestNewHTTPServer_BoundsHeaders`.
