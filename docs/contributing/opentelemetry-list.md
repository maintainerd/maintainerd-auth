# OpenTelemetry Instrumentation Checklist

This file tracks OpenTelemetry observability coverage across the codebase.
Only items that provide real value are listed — CPU-only functions, auto-instrumented
layers (handlers, repositories), and thin middleware are excluded to reduce noise.

- [x] = Instrumented

---

## Infrastructure (Auto-Instrumentation)

- [x] HTTP REST server — `otelhttp.NewHandler()` wraps `:8080`, `:8081` and `:8082`
- [x] gRPC server — `otelgrpc.NewServerHandler()` registered as StatsHandler
- [x] PostgreSQL — `otelgorm` plugin on `*gorm.DB`
- [x] Redis — `redisotel.InstrumentTracing()` on `*redis.Client`
- [x] OTEL TracerProvider initialization — `telemetry.Init()` via `initTelemetry` in `cmd/server/telemetry.go`
- [x] Noop fallback — `noop.NewTracerProvider()` when `OTEL_ENABLED != true`
- [x] Graceful shutdown — deferred `otelShutdown()` with 5s timeout

## Logging & Correlation

- [x] Trace ID / Span ID extraction — `telemetry.TraceIDFromContext()`
- [x] Structured log correlation — `LoggingMiddleware` seeds logger with `trace_id`, `span_id`

## Email (Manual Instrumentation)

- [x] `email.SendEmail` — `otel.Tracer("email").Start(ctx, "smtp.send")`

---

## Where spans come from today

The per-file checklist that used to live here named the pre-refactor
`internal/service/*.go` layout, which no longer exists; every item on it was
already checked. Coverage now follows one rule instead of a list:

- Every domain package (`internal/<domain>`) declares one tracer in its
  `foundation.go` and starts a span in each exported service operation with
  `ctx, span := tracer.Start(ctx, "<domain>.<operation>")`, passing `ctx` on
  (ARC-008). Handlers and repositories are covered by the HTTP, gRPC and GORM
  auto-instrumentation above.
- Platform helpers that do I/O start their own span: SMTP send
  (`internal/platform/email/smtp.go`), the Redis cache
  (`internal/platform/cache/cache.go`), JWT signing
  (`internal/platform/jwt/jwt.go`) and the Redis-backed rate limiter
  (`internal/platform/security/security.go`).
- To find a gap, grep a package for exported service methods without a
  `tracer.Start` call; see `opentelemetry.md` for the conventions.

## Summary

| Layer | Total | Done | Remaining | Priority |
|-------|:-----:|:----:|:---------:|----------|
| Infrastructure (auto) | 7 | 7 | 0 | — |
| Logging & Correlation | 2 | 2 | 0 | — |
| Email (manual) | 1 | 1 | 0 | — |
| Broken context.Background() | 4 | 4 | 0 | High |
| Service Layer | 184 | 184 | 0 | High |
| OAuth Services | 11 | 11 | 0 | High |
| JWT | 4 | 4 | 0 | Medium |
| Security (I/O funcs) | 5 | 5 | 0 | Medium |
| Cache | 5 | 5 | 0 | Low |
| **Total** | **212** | **212** | **0** | |
