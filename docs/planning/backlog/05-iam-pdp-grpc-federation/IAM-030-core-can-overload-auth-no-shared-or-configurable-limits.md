# IAM-030: Core and platform services can overload auth: the REST PDP is unthrottled, gRPC limits are per replica and hard-coded, and gRPC has no concurrency or keepalive limits

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/server/grpc_interceptors.go`, `internal/server/grpc.go`, `internal/server/router.go`, `internal/iam/routes.go` |
| Standard | OWASP API4:2023 (unrestricted resource consumption); gRPC keepalive enforcement policy |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
As the platform's IAM, auth must survive a misbehaving caller, core included. Today:
- `POST /api/v1/authorize` and the policy bundle on `:8080` sit outside every rate limiter.
- The gRPC budget is 600 calls a minute per principal, a constant, kept in each replica's memory. Ten replicas allow 6,000; one replica after a restart has an empty budget. It cannot be tuned per method (a PDP check and a `CreateTenant` cost the same).
- The gRPC server sets no `MaxConcurrentStreams`, keepalive parameters or enforcement policy, so one connection can open unbounded concurrent streams.

## Evidence
- PDP routes are mounted before, and outside, the management group that carries `tenantRateLimit` (`internal/server/router.go:62-66` versus `:42-45`; `internal/iam/routes.go:250-256`).
- `defaultGRPCRateLimit = 600`, `defaultGRPCWindow = time.Minute` (`internal/server/grpc_interceptors.go:35-36`); the in-memory limiter (`:66-110`); one limiter per process (`internal/server/grpc.go:301`).
- Server options are interceptors, the stats handler and 10 MiB message caps only (`grpc.go:299-331`).
- IAM-024 recorded "Limits are per replica … No Redis tier was added".

## Impact / failure scenario
A reconcile loop bug in core, or a hot path in storage that calls the PDP per object, saturates the database through the policy-set loader and takes the platform's sign-in down with it.

## Root cause
The limits were sized for an operator console, not for a system service on every request path.

## Recommended fix
- Make the gRPC limit configurable (`GRPC_RATE_LIMIT_PER_MINUTE`, plus an optional per-method-class override for the PDP and introspection), and keep it in Redis using the REST limiter's Lua script, failing open on Redis errors as the REST limiter does.
- Add the same per-principal limit to the REST PDP group.
- Set `grpc.MaxConcurrentStreams` (for example 100), `keepalive.ServerParameters` (idle 5 m, max age 30 m with grace) and `keepalive.EnforcementPolicy{MinTime: 10s}`.
- Add `RetryInfo` to every `ResourceExhausted` (it is already wired in `apperror/grpc.go`), and document the limits in `docs/integration/core.md` §9 and the environment-variable reference.

## Acceptance criteria
- [ ] With two replicas, a principal's budget is shared.
- [ ] `POST /api/v1/authorize` answers 429 with `Retry-After` past its limit.
- [ ] A client opening more than `MaxConcurrentStreams` streams on one connection is queued, not served unbounded.

## Tests to add
- `internal/server/grpc_interceptors_test.go` against miniredis; `internal/iam` route test for the PDP limit; `docs/operations/load-testing.md` ghz scenario at the configured limit.

## Related
IAM-024, MTN-019, PLT-011. Contract: `docs/integration/core.md` §9. ADR-0006 §3.
