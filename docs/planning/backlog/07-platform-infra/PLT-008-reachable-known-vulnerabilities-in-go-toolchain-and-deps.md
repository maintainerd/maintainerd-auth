# PLT-008: Build pins Go 1.26.6, x/net 0.57.0, grpc 1.83.0 and OTel exporters with 17 known vulnerabilities reachable from this module, including a pre-auth gRPC server panic

| Field | Value |
|---|---|
| Status | ✅ Done (govulncheck to be confirmed by CI) |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (`govulncheck ./...` run locally on 2026-10-15 against go1.26.6) |
| Mode | Both |
| Component | `go.mod` (`go 1.26.6`, `golang.org/x/net v0.57.0`, `google.golang.org/grpc v1.83.0`, `go.opentelemetry.io/otel/sdk/log v0.20.0`, `otlploggrpc v0.20.0`, `otlptrace v1.44.0`), `Dockerfile`, `.github/workflows/ci.yml` |
| Standard | OWASP ASVS V14.2.1 (components free of known vulns); OWASP Top 10 A06:2021 |

## Summary
`govulncheck` reports 17 vulnerabilities whose vulnerable symbols are **called** from this module, across the Go standard library and 4 modules. All have patch-level fixes. The most relevant are a gRPC server panic from a request with a missing `:authority`/`Host` (GO-2026-6443), gRPC and HTTP/2 memory-exhaustion bugs, a `net/textproto` MIME-header memory-limit bypass (reachable from every HTTP/1 listener), an unbounded `Range` header parse in `net/http` (reachable from the SPA `http.FileServer` on :3000/:3001), and two `html/template` context-tracking escapes (used for tenant-editable email templates).

## Evidence
`govulncheck ./...` summary (module: found → fixed):
- Standard library `go1.26.6` → `go1.26.9`: GO-2026-6617 (HTTP/2 HPACK race crash), 6613, 6612, 6611, 6610, 6609 (Range header size), 6608 (net/textproto MIME memory bypass), 6607 (crypto/tls ECH), 6605, 6603 (HTTP/2 trailer memory), 6600 and 6599 (html/template escaping).
- `golang.org/x/net v0.57.0` → `v0.60.0`: GO-2026-6617, 6612, 6611, 6610, 6603.
- `google.golang.org/grpc v1.83.0` → `v1.83.2`: GO-2026-6443 (server panic via missing authority/Host), GO-2026-6348 (heap exhaustion via DATA frame fragmentation). Trace: `internal/server/grpctest/harness.go:36` → `grpc.Server.Serve`. The production server uses the same `grpc.NewServer`/`Serve` path in `internal/server/grpc.go:76-108`.
- `go.opentelemetry.io/otel/sdk/log v0.20.0` → `v0.21.0`: GO-2026-6615 (BatchProcessor busy-spin).
- `.../otlplog/otlploggrpc v0.20.0` → `v0.21.0`: GO-2026-6508 (ignores env TLS certs).
- `.../otlptrace v1.44.0` → `v1.45.0`: GO-2026-6505 (endpoint URL logged).

Reachability notes: `internal/webui/webui.go:67,90` serves SPA assets via `http.FileServer` (Range handling). `internal/platform/email/template.go:8,51-67` renders tenant-stored templates with `html/template`. The REST listeners are plain HTTP/1.1 (`internal/server/rest.go:42-50`), so the HTTP/2-server items apply to gRPC and outbound clients rather than to the REST ports.

CI already runs `govulncheck` (`security.yml:167-191`) and fails on called vulns, so the daily scheduled run is presumably red. That should be checked and fixed together with the bump.

## Impact / failure scenario
- GO-2026-6443: any peer that can open an HTTP/2 stream to `:50051` crashes the whole process (REST included). Without mTLS (`GRPC_ENABLED=true`, `GRPC_REQUIRE_MTLS=false`, the documented default) that means any host on the network.
- Memory-exhaustion DoS on the public HTTP listener (`net/textproto`) and the SPA ports (`Range`).
- Possible XSS in HTML email bodies built from tenant templates (html/template escaping bugs).

## Root cause
The toolchain and dependencies have not been bumped since mid-August, while new advisories were published. Dependabot's gomod group and the Docker `golang:1.26-alpine` digest pin do not move the `go` directive automatically.

## Recommended fix
- Bump `go` in `go.mod` to `1.26.9` (or later) and the CI matrix `go: ["1.26.6"]` (`ci.yml:50`). Re-pin the `golang:1.26-alpine` digest in `Dockerfile:41` and `Dockerfile.local:1`.
- `go get golang.org/x/net@v0.60.0 google.golang.org/grpc@v1.83.2 go.opentelemetry.io/otel/sdk/log@v0.21.0 go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc@v0.21.0 go.opentelemetry.io/otel/exporters/otlp/otlptrace@v1.45.0` and rerun `govulncheck`.
- Make a failing scheduled govulncheck run page someone (it is easy to ignore a red cron).

## Acceptance criteria
- [ ] `govulncheck ./...` reports 0 called vulnerabilities.
- [ ] CI matrix and Dockerfile toolchains match the `go` directive.

## Tests to add
- None functional. Keep the govulncheck gate, and consider `-show verbose` output as a CI artifact.

## Related
- 05-iam-pdp-grpc-federation (gRPC listener exposure and mTLS defaults), PLT-024 (email templates), PLT-027 (release scanning).

## Fix 2026-11-28 (second pass)
Commit `ef673a6f`.
- `go.mod`: `go 1.26.9` (was 1.26.6); the toolchain downloads automatically. The CI matrix (`ci.yml`) is now `1.26.9`; the other jobs read `go.mod`. The release `Dockerfile` already uses `golang:1.26.11-alpine` (PLT-027). `Dockerfile.local` keeps `golang:1.26-alpine` with `GOTOOLCHAIN=auto`, so it fetches 1.26.9.
- Bumped as listed: `golang.org/x/net` v0.60.0, `google.golang.org/grpc` v1.83.2, `go.opentelemetry.io/otel/sdk/log` and `otlplog/otlploggrpc` v0.21.0, `otlptrace` v1.45.0. MVS raised the otel core (`otel`, `sdk`, `metric`, `trace`, `log`) to v1.45.0/v0.21.0, `x/crypto`, `x/sys`, `x/text`, `x/sync`, `genproto` and `proto/otlp`; `go mod tidy` run.
- Required follow-ons, beyond the list: `go.opentelemetry.io/contrib/bridges/otelslog` v0.19.0 → v0.20.0 (v0.19 does not compile against `otel/log` v0.21), and `semconv` v1.41.0 → v1.43.0 in `internal/platform/telemetry` (sdk v1.45's default resource uses schema 1.43; mixing them made `telemetry.Init` fail with "conflicting Schema URL", caught by `TestInit_Enabled`). `pgx/v5` moved from indirect to direct (it is imported directly since `49a7c3d7`).
- Tested: telemetry, shared, server, server/grpctest, cmd/server, app, logging, config, iam and federation pass on go1.26.9.
Not run (forbidden here): `govulncheck`; the CI gate will confirm 0 called vulnerabilities. Not done: paging on a failing scheduled govulncheck run.

## Fix 2026-12-05 (third pass)
govulncheck found four new called advisories. This pass closes them.
- `go.mod`: `go 1.26.11` (was 1.26.9), which closes GO-2026-6859 (`net/http` MaxBytesReader race). The CI matrix (`ci.yml`) is now `1.26.11`. The release `Dockerfile` already used `golang:1.26.11-alpine`. `Dockerfile.local` still uses `GOTOOLCHAIN=auto`.
- `github.com/crewjam/saml` v0.5.1 → v0.5.2 closes GO-2026-6909. v0.5.2 requires a bearer SubjectConfirmation, Conditions and SubjectConfirmationData, and makes assertion parsing namespace-aware. Our own AudienceRestriction check is unchanged. New test: `TestHandleSAMLResponse_RequiresBearerSubjectConfirmation` in `internal/idp/service_saml_acs_test.go`. It fails on v0.5.1, which accepts or panics.
- The OpenTelemetry family moved to v1.47.0 (`otel`, `sdk`, `trace`, `metric`, `log`, `sdk/log`, `sdk/metric`, `otlptrace`, `otlptracegrpc`), with `otlploggrpc` v0.23.0, `exporters/prometheus` v0.69.0, `contrib/bridges/otelslog` v0.21.0, and `otelhttp`/`otelgrpc` v0.72.0. This closes GO-2026-6975 and GO-2026-6974. MVS raised some transitive modules; `go mod tidy` was run.
- `github.com/rabbitmq/amqp091-go` v1.13.0 → v1.14.0 closes GO-2026-6700 (pre-negotiation frame size not enforced; reached from `event.ConnectAMQP`). It was already called on `main`, and CI flagged it once the other four were fixed. This is the smallest fixed version; Dependabot #68 moves it further.
- Go 1.26.11 also closes GO-2026-6809 (`crypto/x509`), and otlptracegrpc v1.47.0 closes GO-2026-6505. Both were called on `main`.
Not run here: `govulncheck` (vuln.go.dev is blocked by the sandbox proxy). The CI gate confirms.
