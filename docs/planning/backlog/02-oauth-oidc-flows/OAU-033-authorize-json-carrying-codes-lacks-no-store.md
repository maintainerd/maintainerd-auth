# OAU-033: Authorize / consent / continue JSON responses that carry authorization codes are sent without Cache-Control: no-store

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_authorize.go`, `internal/oauth/handler_callback.go`, `internal/platform/response/response.go` |
| Standard | RFC 6749 §5.1 (credentials in responses: `Cache-Control: no-store`), RFC 9700 §4.2 (code leakage) |

## Summary
The token endpoint and OAuth error writer set `Cache-Control: no-store` / `Pragma: no-cache`, but the success responses of `GET /oauth/authorize`, `POST /oauth/consent`, `POST /oauth/authorize/continue` and `POST /oauth/broker/resume` — whose body contains `redirect_uri?code=…` (and for broker resume, potentially an access token) — go through the generic `resp.Success` writer, which sets no cache headers. `GET /oauth/authorize` is a cacheable method; a browser or intermediary cache could retain a live authorization code.

## Evidence
`internal/oauth/handler_authorize.go:154-156,234-236,278-280` and `internal/oauth/handler_callback.go:110-113` use `resp.Success(...)`; `internal/platform/response/response.go:142-145`:
```go
func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
```
Contrast `internal/oauth/handler_token.go:277-283` (`writeOAuthJSON`) and `internal/platform/apperror/oauth_error.go:30-36`. No global no-store middleware (`grep no-store internal/platform/middleware internal/server` → none).

## Impact / failure scenario
Shared-device or misconfigured proxy cache stores the JSON for `GET /api/v1/oauth/authorize?…`; a later reader obtains a code (short-lived and PKCE-bound for public clients, so impact is limited; confidential clients without PKCE are more exposed).

## Root cause
Interaction endpoints reuse the generic REST response helper.

## Recommended fix
Use `writeOAuthJSON` (or set `Cache-Control: no-store`, `Pragma: no-cache`) on every response that contains a code, consent challenge, or token; consider a small middleware on the `/oauth` router that sets `no-store` for all non-discovery responses.

## Acceptance criteria
- [ ] All `/oauth/*` responses except discovery/JWKS carry `Cache-Control: no-store`.

## Tests to add
- Handler tests asserting headers on authorize success, consent success, continue, broker resume.

## Related
OAU-001 (codes returned as JSON), OAU-002.

## Fix 2026-11-28
- Already fixed by the response writer's default `Cache-Control: no-store` + `Pragma: no-cache` (PLT-032, commit 4a9eb318): authorize, consent, continue and broker resume all use `resp.Success`.
- Pinned with `TestAuthorize_CodeResponseIsNoStore` (passes; no fix needed here).
