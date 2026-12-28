# PLT-070: A server with OpenTelemetry on refused to start after the package update

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/platform/telemetry |

## Problem

The new OpenTelemetry packages describe their data in a newer schema than the one this code named. Joining the two is an error, so a server with `OTEL_ENABLED=true` did not start. The unit tests found it while the packages were updated; no release had it.

## Fix

The service's own attributes carry no schema of their own, so they join any version, and the names come from the current package.

## Tests

`internal/platform/telemetry`.
