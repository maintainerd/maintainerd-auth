# OAU-043: PAR accepts a `request_uri` (and `request`) inside the pushed request

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case P-OAU-68) |
| Mode | Both |
| Component | `internal/oauth/handler_par.go`, `internal/oauth/validation_par.go` (validation of the pushed parameters) |
| Standard | RFC 9126 §2.1 "The request_uri authorization request parameter is one exception, and it MUST NOT be provided" |
| Found | QA run 2026-12-23, protocol lane |

## Summary
`POST /api/v1/oauth/par` with an extra `request_uri=urn:ietf:params:oauth:request-uri:abc` answers 200 and stores a new request_uri. RFC 9126 §2.1 forbids `request_uri` inside a pushed request, and the discovery document says request objects are unsupported (`request_parameter_supported: false`), so `request` should be refused too.

## Evidence
- Case P-OAU-68: a valid pushed request plus `request_uri=…` → 200 with a `request_uri`.
- `/oauth/authorize` already refuses both parameters (P-OAU-23), so PAR is the only entry that lets them through.

## Impact / failure scenario
A request_uri could be chained to another reference and the stored parameters are not what the client thinks it pushed; it also contradicts the metadata. Low risk, but a conformance failure.

## Recommended fix
Reject `request_uri` and `request` in the PAR handler with `invalid_request` (and `request_not_supported` for `request`), as the authorize endpoint does.

## Acceptance criteria
- [ ] A PAR carrying `request_uri` or `request` answers 400 and stores nothing.

## Tests to add
- Remove the `knownBug('<ID>', …)` line from P-OAU-68 in `web/e2e/tests/identity/protocol/par.spec.ts`.
