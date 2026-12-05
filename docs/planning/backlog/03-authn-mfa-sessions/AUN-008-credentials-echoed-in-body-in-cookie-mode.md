# AUN-008: In cookie-delivery mode the login/MFA/register responses still return the access and refresh tokens in the JSON body, defeating the httpOnly design

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Best practice |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/response/response.go`, `internal/authn/handler_login.go`, `internal/authn/handler_register.go`, `internal/platform/cookie/cookie.go` |
| Standard | OWASP ASVS v4 V3.4.1–V3.4.3 / V8.2.3; OWASP Session Management Cheat Sheet (credential storage in the browser) |

## Summary
`SuccessWithCookies` / `CreatedWithCookies` set the `__Host-`/`__Secure-` httpOnly cookies **and then** serialize the same `LoginResponseDTO` — including `access_token`, `id_token` and `refresh_token` — into the response body. A browser client that opted into cookie delivery (`X-Token-Delivery: cookie`) still receives the raw bearer credentials in JavaScript-reachable memory, so the main benefit of httpOnly cookies (an XSS cannot exfiltrate the long-lived refresh credential) is lost at exactly the moment it is most valuable.

## Evidence

`internal/platform/response/response.go:57`
```go
func SuccessWithCookies(w http.ResponseWriter, r *http.Request, data interface{}, message string) {
	if r.Header.Get("X-Token-Delivery") == "cookie" {
		cookie.SetAuthCookies(w, data)
	}
	writeJSON(w, http.StatusOK, response{Success: true, Data: data, Message: message})
}
```
`data` is the full DTO; `internal/authn/types.go` declares `access_token`, `id_token` and `refresh_token` as plain JSON fields on `LoginResponseDTO`/`RegisterResponseDTO`, with no suppression in cookie mode. `CreatedWithCookies` (`:80`) is identical.

Call sites that take this path with cookie delivery: `handler_login.go:198` (login), `:257` (MFA verify), `handler_register.go:150` and `:204` (register / invite register), `handler_magic_link.go:214` (magic link), and `handler_login.go:474` (refresh, where `cookie.SetAuthCookies` is called and `resp.Success` then writes the rotated pair into the body too).

The cookie layer itself is correct and deliberate — `internal/platform/cookie/cookie.go:131` documents the `__Host-`/`__Secure-` prefixes and HttpOnly, and the refresh cookie is path-scoped to `/api/v1/refresh-token` (`:122`). The body echo undoes that scoping as well: the refresh credential, which the browser would otherwise only ever send to one path, is handed to page JavaScript.

The first-party SPA does not persist it (`web/identity/src/store/auth/actions.ts:52` discards the body and calls `fetchAccount()`), so this is a latent exposure rather than an active leak — but the server should not be handing it out.

The codebase already does the right thing for one secret on the same response: `handler_login.go:249`
```go
	if tokenResponse != nil && tokenResponse.TrustedDeviceToken != "" && cookieMode {
		...
		cookie.SetTrustedDeviceCookie(w, tokenResponse.TrustedDeviceToken, tokenResponse.TrustedDeviceMaxAge)
		tokenResponse.TrustedDeviceToken = ""
	}
```

## Impact / failure scenario
An XSS (or a malicious third-party script, or a browser extension reading the XHR response) on the identity surface during a login or refresh captures a refresh credential valid for the full refresh TTL (30 days by default) and no longer path-restricted once it is in the attacker's hands. The attacker can mint access tokens out-of-band from the browser entirely. The deliberate `__Host-`/httpOnly/path-scoping design is reduced to protecting only the steady state, not the issuance moment.

## Root cause
Cookie delivery was added as an *additional* channel on top of the original body-based contract rather than as an alternative to it, and the response helper has no notion of suppressing the fields it just moved into cookies.

## Recommended fix
- When cookies are set, serialize a redacted copy of the DTO: blank `access_token`/`id_token`/`refresh_token`, keep `expires_in`, `session_id`, `require_password_change` and the MFA fields so the SPA still has everything it needs.
- Leave the body unchanged for bearer clients (no `X-Token-Delivery: cookie`).
- Apply the same treatment on the refresh path (`handler_login.go:474-477`).
- Generalize the `TrustedDeviceToken` pattern above rather than repeating it per field.

## Acceptance criteria
- [ ] With `X-Token-Delivery: cookie`, login / MFA verify / register / magic-link / refresh responses carry no credential values in the body.
- [ ] Without the header, the body is unchanged (bearer clients keep working).
- [ ] The identity and console SPAs work end-to-end against the redacted body.

## Tests to add
- `internal/platform/response/response_test.go`: cookie mode redacts the credential fields; non-cookie mode does not.
- `internal/authn/handler_login_test.go`: cookie-mode login sets `Set-Cookie` and returns blank credentials in the body.
- `internal/authn/handler_login_test.go`: cookie-mode refresh does the same.

## Related
- AUN-007 — the unverified-account registration path issues one of these refresh credentials.
- Area 02 (OAuth flows) owns the equivalent question at the token endpoint.

## Fix 2026-11-28
Commit 95fcc7d5. `response.SuccessWithCookies`/`CreatedWithCookies` (`internal/platform/response/response.go`) blank `AccessToken`, `IDToken` and `RefreshToken` in the body once they are set as cookies (`X-Token-Delivery: cookie`), using a copy so the caller's DTO is not mutated. The cookie-mode refresh in `LoginHandler.RefreshToken` does the same through the exported `response.WithoutBearerTokens`. Bearer clients still get the tokens in the body. `expires_in`, `session_id`, the MFA fields and the password-change fields are kept. The identity SPA reads `access_token` only for `require_password_change`, a response that never carries tokens.
- Test: `TestSuccessWithCookies_CookieModeOmitsTokensFromBody`. It fails without the fix.
