# ECO-034: The Go SDK's HTTP guard answers 401/403 with no `WWW-Authenticate` header and sends JSON labelled as text/plain

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go` (`Middleware`, `RequireScope`) |
| Standard | RFC 6750 §3 (`WWW-Authenticate: Bearer error="invalid_token"` / `insufficient_scope`); RFC 9110 §11.6.1 |
| Found | Re-audit 2026-11-28 |

## Summary
`Verifier.Middleware` and `RequireScope` reply with `http.Error(w, `{"error":"…"}`, code)`. That sets `Content-Type: text/plain; charset=utf-8` and no `WWW-Authenticate` header. Standard client libraries (oidc-client-ts, AppAuth, Spring's WebClient filters) read `WWW-Authenticate` to tell an expired token (refresh and retry) apart from a wrong token or missing scope (fail). Without the header they treat every 401 the same way. An integrator debugging "invalid token" gets no reason at all.

## Evidence
- `maintainerd-sdk/auth/verifier.go:110-118`:
  ```go
  http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
  ...
  http.Error(w, `{"error":"invalid token"}`, http.StatusUnauthorized)
  ```
- `verifier.go:130-132`: `http.Error(w, `{"error":"insufficient scope"}`, http.StatusForbidden)`.
- Auth itself does set the header: `maintainerd-auth/internal/platform/middleware/multi_issuer_middleware.go:180-183` (`respError401`).

## Impact / failure scenario
A JSON parse of the body fails in clients that honour `Content-Type`. Clients cannot tell `invalid_token` from `insufficient_scope`, so an expired token is never refreshed automatically. The user is bounced or sees a generic error.

## Root cause
The guard uses `http.Error` as a shortcut. The response shape was never specified.

## Recommended fix
Keeps the status codes and the JSON body exactly as they are now.
- Set `Content-Type: application/json` and `WWW-Authenticate: Bearer error="invalid_token"` (401) or `Bearer error="insufficient_scope", scope="<needed>"` (403). Add `realm` if desired.
- Do not put the verification error text in the header (that would leak detail). A fixed `error_description` per class is enough.

## Acceptance criteria
- [ ] 401 responses from `Middleware` carry `WWW-Authenticate: Bearer error="invalid_token"` (or no `error` when the credential is missing, per RFC 6750 §3.1) and a JSON content type.
- [ ] 403 responses from `RequireScope` carry `error="insufficient_scope"`.

## Tests to add
- `auth/verifier_test.go`: header and content-type assertions for missing, invalid, and insufficient-scope cases.

## Related
ECO-027 (no Go verifier tests), area 01 TOK-018 (auth's own 401s).

## Fix 2026-11-28
- Go `auth/verifier.go`: `Middleware`/`RequireScope` reply with `Content-Type: application/json` and `WWW-Authenticate`: `Bearer` (missing), `Bearer error="invalid_token"` (401), `Bearer error="insufficient_scope", scope="…"` (403). Status codes and JSON bodies are unchanged; no verification detail goes in the header.
- Tests: `TestMiddleware` header and content-type assertions. They failed before the fix (text/plain, no header).
