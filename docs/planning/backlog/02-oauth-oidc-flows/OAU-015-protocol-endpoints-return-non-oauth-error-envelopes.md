# OAU-015: Protocol endpoints answer with the app's generic error envelope (and opaque invalid_request) instead of RFC 6749 §5.2 errors

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_authorize.go`, `handler_par.go`, `handler_device.go`, `handler_ciba.go`, `handler_session.go`, `routes.go`, `validation_device.go`, `validation_ciba.go`, `handler_token.go`, `internal/platform/apperror/oauth_error.go`, `internal/platform/middleware/rate_limit.go` |
| Standard | RFC 6749 §5.2 (error JSON, 401 + WWW-Authenticate for invalid_client), RFC 9126 §2.3, RFC 8628 §3.5, RFC 9449 §5 (`invalid_dpop_proof`) |

## Summary
Many OAuth/OIDC endpoints emit `{"success":false,"error":"Validation failed","details":…}` (or an empty 400, or a 429 app envelope) instead of `{"error":"<code>","error_description":"…"}`. Libraries parse only the RFC shape, so integrators see a generic "invalid request"/"unexpected response" with no code. Device and CIBA validators additionally demand `client_id` in the body even when the client authenticates with HTTP Basic, which RFC 6749 §2.3.1 permits — so `client_secret_basic` clients fail before authentication. Several distinct conditions collapse into `invalid_request`, which matches the owner's "invalid request from other domains" reports.

## Evidence
- Generic envelope: `resp.ValidationError` at `handler_authorize.go:86`, `handler_par.go:38`, `handler_device.go:33,70,91,125`, `handler_ciba.go:36,60`, `handler_session.go:81`; `resp.Error(…"invalid form data")` at `handler_par.go:22`, `handler_device.go:23`, `handler_session.go:27,72`. Helper: `internal/platform/response/response.go:121-127`.
- `internal/oauth/routes.go:111-114` — token dispatcher answers a form-parse failure with a bare `400` and no body.
- `internal/platform/middleware/rate_limit.go:97-98` — 429 with app envelope on `/oauth/token`.
- `internal/oauth/validation_device.go:44-46` and `validation_ciba.go:50` require body `client_id`; handlers validate **before** reading Basic credentials (`handler_device.go:83-95`), unlike token-exchange which resolves Basic first (`handler_token_exchange.go:69-70`, "B3").
- `internal/oauth/handler_token.go:82` — DPoP proof failures are `invalid_request` with `"invalid_dpop_proof: …"` in the description instead of error code `invalid_dpop_proof`.
- `internal/platform/apperror/oauth_error.go:156-162,30-36` — `invalid_client` is 401 but no `WWW-Authenticate` header is ever set.
- `internal/oauth/service_authorize.go:270,274` — a client that exists but belongs to another tenant than the login host is reported as `invalid_request: unknown client_id` (see OAU-002 for the cause).

## Impact / failure scenario
- Go x/oauth2 device client using `AuthStyleInHeader` polls `/oauth/token` → `400 {"success":false,"error":"Validation failed","details":{"client_id":"client_id is required"}}` → `oauth2: cannot fetch token` with no error code.
- openid-client receiving the envelope throws "expected 200 OK with body but got 400 / unexpected response" — integrators cannot tell `invalid_scope` from `invalid_client`.
- A tenant-B client used on tenant A's login host shows "invalid_request unknown client_id", which looks like a typo in client_id rather than a host/tenant mismatch.

## Root cause
Handlers reuse the generic REST validation helper instead of an OAuth error writer; Basic-auth resolution happens after DTO validation on several endpoints.

## Recommended fix
- Add `writeOAuthValidationError(w, err)` → `apperror.NewOAuthInvalidRequest(<first field message>).WriteJSON(w)` and use it on every protocol endpoint (authorize JSON API, PAR, device, CIBA, end_session, backchannel, token dispatcher parse failure).
- Resolve credentials (Basic or body) before validation everywhere; drop the body `client_id` requirement when Basic is present.
- Return `invalid_dpop_proof` (and `WWW-Authenticate: DPoP error="invalid_dpop_proof"` where applicable).
- Add `WWW-Authenticate: Basic realm="…"` to 401 `invalid_client` when the client used the Authorization header.
- Throttled protocol requests: OAuth-shaped body (`slow_down` for polling, otherwise `temporarily_unavailable`) + `Retry-After` (OAU-008).
- Make the tenant-mismatch description explicit ("client_id is not registered for this login host/tenant").

## Acceptance criteria
- [ ] Every 4xx from `/oauth/{authorize,par,token,revoke,device_authorization,ciba,end_session,logout/backchannel}` has `Content-Type: application/json` and an RFC `error` member.
- [ ] Device and CIBA requests authenticated only via HTTP Basic succeed.
- [ ] DPoP failures return `error=invalid_dpop_proof`.

## Tests to add
- Table-driven handler tests asserting the JSON shape for each endpoint's validation failure.
- Device poll with Basic auth and no body client_id → `authorization_pending`.

## Related
OAU-002, OAU-008, OAU-013, OAU-014.

## Re-audit 2026-11-28
Extra evidence: the dispatcher picks the grant with `req.FormValue("grant_type")` (`internal/oauth/routes.go:115`), which also reads the URL query, while the token handler reads `PostFormValue` (`internal/oauth/handler_token.go:49`). A `grant_type` in the query string can route a request to the device / CIBA / token-exchange handler; RFC 6749 §3.2 requires body parameters. Use `PostFormValue` in the dispatcher.

## Fix 2026-11-28
**Changed (all in `internal/oauth`).**
- **Error shape.** Request-parameter and form-parse failures now return RFC 6749 §5.2 `{"error":"invalid_request","error_description":…}` through the new `writeOAuthValidationError` (`foundation.go`) or `apperror.NewOAuthInvalidRequest`. This covers authorize (JSON API), PAR, device_authorization, the device and CIBA token grants, CIBA initiate, end_session (POST form) and back-channel logout. Before, they returned the app envelope.
- **Token dispatcher.** A form-parse failure now returns `invalid_request` JSON instead of an empty 400. The grant is picked with `PostFormValue` (Re-audit 2026-11-28), so a query `grant_type` no longer routes the request.
- **HTTP Basic clients.** PAR, device_authorization, the device token grant, CIBA initiate and the CIBA token grant now read client credentials before validating. A Basic-only client (`client_secret_basic`, no body `client_id`) passes validation, and `req.ClientID` is the authenticated id.
- **DPoP.** An invalid proof at `/oauth/token` now returns `error=invalid_dpop_proof` (400, RFC 9449 §5).
- **Tenant mismatch.** A client_id that belongs to another tenant than the login host now says `client_id is not registered for the tenant of this login host` (`Authorize` and `PrepareAuthorize`). An unknown or inactive client still says `unknown or inactive client context`. The session-tenant path with no recognised host still says `unknown client_id`.

The hosted login UI's interaction XHRs (consent, `/device` verify, CIBA approve/deny, `/authorize/continue`) keep the app envelope, because the SPA parses it there.

**Tests** (fail without the fix): `TestProtocolEndpoints_FailuresUseOAuthErrorShape` (13 cases), `TestProtocolEndpoints_AcceptBasicAuthWithoutBodyClientID`, `TestOAuthPublicRoute_TokenDispatchIgnoresQueryGrantType`, `TestOAuthTokenHandler_InvalidDPoPProofErrorCode` (all in `internal/oauth/oauth_error_shape_test.go`), plus description asserts in `TestOAuthAuthorizeService_RequestHostTenantBinding`.

**Still open (outside `internal/oauth`).**
- `WWW-Authenticate: Basic` on 401 `invalid_client` (`internal/platform/apperror/oauth_error.go`, or the token/revoke handlers once the client's auth method is known).
- The rate limiter's 429 on protocol endpoints still uses the app envelope with no `Retry-After` (`internal/platform/middleware/rate_limit.go`, OAU-008).

## Fix 2026-11-28 (sweep)
- Not changed: both remaining items live in `internal/platform/apperror` / `internal/platform/middleware`, another fixer's area this sweep.

## Fix 2026-11-28 (sweep 4)
- `apperror.OAuthError.WriteJSON` adds `WWW-Authenticate: Basic realm="oauth"` to every 401 `invalid_client` (RFC 6749 §5.2).
- The rate limiter's 429 (`internal/platform/middleware/rate_limit.go`, IP and tenant limiters) on the OAuth protocol endpoints (`/oauth/token`, `revoke`, `introspect`, `par`, `device_authorization`, `ciba`, `register`, `userinfo`) now answers `{"error":"temporarily_unavailable",…}` — the registered retryable OAuth code — instead of the app envelope. `Retry-After` was already set. Other endpoints (and the SPA's interaction XHRs) keep the app envelope.
- Tests: `TestOAuthError_WriteJSON/invalid_client_names_the_Basic_scheme`, `TestWriteRateLimited_OAuthProtocolEndpointsUseOAuthShape` (both fail on the old code).
