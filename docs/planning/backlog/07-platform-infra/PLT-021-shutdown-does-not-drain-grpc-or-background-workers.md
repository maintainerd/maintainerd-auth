# PLT-021: SIGTERM shutdown drains only the HTTP servers; gRPC GracefulStop, the outbox relay, retrier, retention and AMQP workers are abandoned when the process exits

| Field | Value |
|---|---|
| Status | ✅ Done (drain complete; goleak not adopted, the Run-returns tests cover goroutine exit) |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `cmd/server/bootstrap.go`, `internal/server/rest.go`, `internal/server/grpc.go`, `internal/app/services.go`, `internal/event/{relay,retrier,retention_runner,service_event}.go` |
| Standard | plan/16-security-baseline.md "Graceful shutdown — drains in-flight work on SIGTERM"; 12-factor IX (disposability) |

## Summary
`StartRESTServer` owns the process lifetime. On SIGTERM it calls `Shutdown` on the HTTP servers and returns, and `run()` then returns from `main`. The background context is cancelled by a `defer` at that same moment, so the gRPC server's `GracefulStop` goroutine starts just as the process exits and never completes. In-flight RPCs (core's provisioning calls in ecosystem mode) are cut. The event relay, webhook retrier, retention runner, write gate and AMQP connection are created in `app.NewApp` with their own `stopCh`/`context.Background()` and are never stopped. `eventService.Shutdown()` exists but has no caller. The DB pool and Redis client are never closed. Readiness is not flipped before the listeners close, so in Kubernetes requests routed during endpoint propagation get connection-refused.

## Evidence
`cmd/server/bootstrap.go:117-123`:
```go
bgCtx, cancelBackground := context.WithCancel(ctx)
defer cancelBackground()
...
startBackgroundWorkers(bgCtx, application, serverApplication)
return appserver.StartRESTServer(serverApplication)
```
`internal/server/grpc.go:94-99`: `go func() { <-ctx.Done(); …; s.GracefulStop() }()`. Nothing waits on it.
`internal/server/rest.go:128-143`: a single 30 s context, `Shutdown` each server, `return nil`.
`internal/app/services.go:180-196`: `event.NewRelay(...)`, `event.NewBackgroundRetrier(...)`, `retentionRunner.Start()`. Their goroutines use `context.Background()` (`relay.go:82`, `retrier.go:258`).
`internal/event/service_event.go:90-95`: `Shutdown()` stops the relay, and `grep -rn "\.Shutdown()" internal cmd` shows no production caller.
`Dockerfile:94-96` comment: "drains all four HTTP servers gracefully (30s)". The gRPC listener and workers are not mentioned.

## Impact / failure scenario
- Rolling deploys and scale-downs abort in-flight gRPC provisioning or PDP calls (callers see `UNAVAILABLE`) and mid-flight webhook POSTs. History rows stay `pending` and claimed outbox rows wait 5 min to be re-claimed, causing duplicate or late deliveries. At-least-once semantics prevent loss but not duplicates.
- OTel shutdown runs while workers may still emit, so final spans and logs are lost.
- In-cluster requests during the endpoints-propagation window fail, contradicting the runbook's "rolling restarts drop no traffic".

## Root cause
Lifecycle ownership is split: `app.NewApp` starts workers with no stop handle, and `cmd/server` only knows about HTTP and gRPC via context cancellation without joins.

## Recommended fix
- Give `App` a `Shutdown(ctx)` that stops the relay, retrier, retention runner, write gate and AMQP, then closes Redis and the DB. Call it from `run()` after HTTP shutdown and before OTel shutdown.
- Make `StartGRPCServer` return a stop function (or an `errgroup`) and wait for `GracefulStop` with a deadline (`Stop()` on timeout).
- On SIGTERM: set readiness to 503, sleep a configurable pre-stop delay (for example 5 s), then shut down listeners.
- Pass a cancellable context into the relay and retrier loops instead of `context.Background()`, so in-flight HTTP deliveries abort promptly.

## Acceptance criteria
- [ ] After SIGTERM, an in-flight gRPC call completes (or receives a graceful error) before exit.
- [ ] Relay, retrier and retention goroutines exit (verified with `goleak` in a test) and DB/Redis are closed.
- [ ] `/readyz` returns 503 during the drain window.

## Tests to add
- `cmd/server` test with stubbed servers asserting shutdown order (readiness off → HTTP → gRPC → workers → stores → telemetry).
- `go.uber.org/goleak` in `internal/event` tests for relay/retrier `Shutdown`.

## Related
- PLT-015 (duplicate deliveries), PLT-029 (gRPC failure not reflected in readiness), 08-ecosystem-sdk-integration (core's retry behaviour on `UNAVAILABLE`).

## Fix 2026-11-28 (second pass)
Commit `4b2abd33`. Shutdown order is now readiness off → HTTP drain → gRPC drain → event workers → Redis/DB:
- `StartRESTServer` sets `draining` on the signal; `handleReady` then answers 503 "shutting down" before the HTTP servers' 30 s `Shutdown`.
- `serveGRPC` waits for `GracefulStop` to finish (forces `Stop()` after `grpcDrainTimeout` = 25 s) before returning. `startBackgroundWorkers` returns a wait func for the gRPC goroutine, and `run()` cancels the background context and waits on it after REST returns.
- `App.Shutdown()` stops, in order, the relay (no new deliveries), the retrier and the retention runner (both gained `Shutdown()`), and the write gate, then closes Redis and the DB pool. `run()` calls it last.
- Tests: `TestHandleReady_DrainingIsNotReady` and `TestBackgroundWorkers_Shutdown` (retrier and retention goroutines exit). Neither built before. The event, server, app and cmd/server packages pass.
Not done:
- A configurable pre-stop sleep between readiness-off and listener close. Kubernetes `preStop` can provide it.
- Passing a cancellable context into the relay and retrier HTTP deliveries; they still use `context.Background()`, so an in-flight delivery runs to its own timeout.
- AMQP close: `ConnectAMQP`'s close func is still discarded in `initServices`.
- The cmd/server shutdown-order test with stubbed servers, and goleak.
- The Dockerfile comment still mentions only the HTTP servers.

## Fix 2026-11-28 (sweep)
Commit `d5f319fb`.
- Delivery context: `Relay` and `BackgroundRetrier` own a context that `Shutdown` cancels (before waiting), and pass it to every delivery instead of `context.Background()`. An in-flight webhook POST or broker publish aborts at once. `attemptOnce` treats a failure whose parent context is cancelled as our shutdown, not the receiver: it reschedules the history row as `pending` with `next_retry_time = now` and the attempt count unchanged, so another replica retries it and it is never dead-lettered or counted toward quarantine. A cancelled broker publish leaves the outbox arm unmarked, so it is re-claimed (at-least-once, as before).
- AMQP close: `initServices` keeps `ConnectAMQP`'s close func; `App.Shutdown` calls it right after the relay stops (the only publisher), before Redis/DB.
- Pre-stop delay: `SHUTDOWN_DELAY_SECONDS` (default 0, so behaviour is unchanged unless set). `beginDrain` turns readiness to 503 and then waits that long before the HTTP servers' `Shutdown`. Documented in the env reference with the Kubernetes guidance.
- Dockerfile comment now describes the real order (readiness off, delay, HTTP 30 s, gRPC 25 s, workers).
- Tests: `TestRelay_ShutdownCancelsInFlightDelivery` (a delivery blocked on a silent receiver; Shutdown returns), `TestAttemptOnce_ShutdownReschedulesWithoutSpendingAnAttempt` (last attempt, cancelled ctx: pending, attempt 0, no dead letter, no failure count), `TestBeginDrain_ReadinessOffThenDelay`. The first two fail on the old code (checked with `go test -overlay` against the previous files); the third did not build. Event, app, server and config packages pass.
- Left: goleak and the cmd/server shutdown-order test with stubbed servers.
