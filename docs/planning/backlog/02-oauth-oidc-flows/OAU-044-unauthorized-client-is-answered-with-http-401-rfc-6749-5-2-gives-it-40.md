# OAU-044: `unauthorized_client` is answered with HTTP 401; RFC 6749 §5.2 gives it 400

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases P-OAU-48 and P-OAU-52) |
| Mode | Both |
| Component | `internal/platform/apperror/oauth_error.go:86-92` (`NewOAuthUnauthorizedClient`, `StatusCode: http.StatusUnauthorized`), `NewOAuthAccessDenied` (`:96-102`, 403) |
| Standard | RFC 6749 §5.2 (all token-endpoint errors are 400 except `invalid_client`), RFC 8628 §3.5 (`access_denied` at the device poll) |
| Found | QA run 2026-12-23, protocol lane |

## Summary
A client that is authenticated but not registered for the grant it asks for gets `{"error":"unauthorized_client"}` with HTTP **401**. RFC 6749 §5.2 reserves 401 for `invalid_client` (with a `WWW-Authenticate` challenge when the client used the Authorization header); `unauthorized_client`, `invalid_grant`, `invalid_scope` and the rest are 400. `access_denied`, which the device grant returns to a polling client after the user denies, is 403 in the same way.

## Evidence
- `POST /api/v1/oauth/token` with `grant_type=client_credentials` from a client registered only for `authorization_code` → 401 `{"error":"unauthorized_client","error_description":"client is not authorized for client_credentials grant"}` (P-OAU-48).
- The same 401 for `refresh_token`, `device_authorization`, `ciba` and token exchange; `oauth_error_test.go:136` pins the 401 (`{"UnauthorizedClient", NewOAuthUnauthorizedClient, "unauthorized_client", 401}`).
- Device poll after "Deny" → `access_denied` with a non-400 status (P-OAU-52).

## Impact / failure scenario
Client libraries treat a 401 from the token endpoint as "credentials rejected" and retry authentication or drop the stored secret; a mis-registered grant is then reported as a credential failure. Strict clients reject the non-RFC status.

## Recommended fix
Return 400 from `NewOAuthUnauthorizedClient` and `NewOAuthAccessDenied` when raised at the token, PAR, device-authorization and CIBA endpoints (keep 403 where `access_denied` is an authorize-endpoint redirect concern). Update `oauth_error_test.go`.

## Acceptance criteria
- [ ] A registered-but-not-for-this-grant client gets 400 `unauthorized_client` at /token, /device_authorization and /ciba.
- [ ] A denied device code polls as 400 `access_denied`.
- [ ] `invalid_client` stays 401 with `WWW-Authenticate`.

## Tests to add
- Remove the `knownBug('<ID>', …)` lines from P-OAU-48 (`token-client-credentials.spec.ts`) and P-OAU-52 (`token-device-ciba-exchange.spec.ts`).

## Also found
Same class at the device flow: a denied `device_code` poll answers 403 where RFC 8628 §3.5 and RFC 6749 §5.2 say 400 `access_denied` (case I-CON-35); CIBA already answers 400.
