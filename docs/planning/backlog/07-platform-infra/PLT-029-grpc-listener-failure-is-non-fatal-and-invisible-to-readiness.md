# PLT-029: gRPC listener failure (bad TLS material, port in use) is only logged; the pod stays Ready with no PDP/control plane

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `cmd/server/workers.go`, `internal/server/grpc.go`, `internal/server/health.go` |
| Standard | plan/12-supervision-and-availability.md (health must reflect "working", not "running") |

## Summary
`startBackgroundWorkers` runs `StartGRPCServer` in a goroutine and only logs a returned error ("gRPC is best-effort alongside REST"). When gRPC is enabled, `serveGRPC` can fail after startup has passed config validation: an unreadable or mismatched cert, a client CA that loads at `config.Init` but fails at listener time, or `net.Listen` on a taken port. The REST servers keep running, `/readyz` checks only DB, Redis and JWKS, and the gRPC health service never comes up. In ecosystem mode, core's provisioning and peer services' PDP and introspection calls fail while the orchestrator and Kubernetes see a healthy pod.

## Evidence
`cmd/server/workers.go:78-84`:
```go
// gRPC is best-effort alongside REST: failures are logged here while REST
// keeps owning process lifetime and graceful shutdown.
go func() {
    if err := startGRPCServer(ctx, serverApplication); err != nil {
        slog.Error("gRPC server error", "error", err)
    }
}()
```
`internal/server/grpc.go:65-69` (`net.Listen` error returned) and `:71-75` (TLS option errors returned).
`internal/server/health.go:38-79`: `handleReady` has no gRPC dependency.

## Impact / failure scenario
After a certificate rotation with a bad file, every auth replica stays Ready. Core's gRPC calls (setup, tenant/client provisioning) and service PDP checks fail with `UNAVAILABLE`, but no rollout or restart is triggered because liveness and readiness are green.

## Root cause
gRPC was treated as optional even when explicitly enabled.

## Recommended fix
When `GRPC_ENABLED` or `CONTROL_PLANE_ENABLED` is true, make a gRPC startup failure fatal (return it from `run()`), or record the gRPC state in an atomic that `/readyz` reports as `grpc: "down"` → 503. Keep "best-effort" only when gRPC is disabled.

## Acceptance criteria
- [ ] With `GRPC_ENABLED=true` and a port conflict, the process exits non-zero (or `/readyz` returns 503 with `grpc: down`).
- [ ] With gRPC disabled, readiness is unaffected.

## Tests to add
- `cmd/server` test with a stubbed `startGRPCServer` returning an error, asserting a fatal exit or a readiness flip.
- `health_test.go`: readiness includes gRPC status when enabled.

## Related
- PLT-021 (shutdown ordering), 05-iam-pdp-grpc-federation, 08-ecosystem-sdk-integration.

## Fix 2026-11-28 (second pass)
Commit `958747df`. I took the readiness option rather than a fatal exit: exiting from the worker goroutine would skip the REST graceful shutdown. When `startGRPCServerOn` returns an error with gRPC enabled (listen failure, TLS option error, `Serve` failure), it sets `grpcDown`. `handleReady` then reports `dependency.grpc = "down"` and 503 on every readiness port; the public port still shows only the status. With `GRPC_ENABLED=false` no `grpc` field appears and readiness is unchanged. A graceful stop makes `Serve` return nil, so shutdown does not flip it.
Tests: `TestHandleReady_ReportsFailedGRPC` (enabled + down → 503 `grpc:"down"`; disabled → 200, no field) and `TestStartGRPCServer_ListenFailureMarksDown` (a port the test holds → error and flag set). Both did not build before (no flag). The server package passes.
