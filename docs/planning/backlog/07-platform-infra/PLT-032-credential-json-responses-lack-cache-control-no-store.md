# PLT-032: Login, register, magic-link, MFA and refresh JSON responses carry credentials without `Cache-Control: no-store`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/response/response.go`, `internal/authn/handler_login.go`, `internal/authn/handler_register.go`, `internal/authn/handler_magic_link.go` |
| Standard | RFC 6749 §5.1 (token responses `Cache-Control: no-store`), OWASP ASVS 8.2.1 (anti-caching headers for sensitive data) |
| Found | Re-audit 2026-11-28 |

## Summary
The OAuth token, userinfo and error paths set `Cache-Control: no-store`. The app's own credential endpoints do not: every `resp.*` helper writes only `Content-Type`. Login, MFA verify, register, invite register, magic-link sign-in and refresh return access, ID and refresh tokens (and MFA challenge tokens) in JSON with no caching directive, and no middleware adds one.

## Evidence
`internal/platform/response/response.go`: `writeJSON` sets only `Content-Type: application/json`; `SuccessWithCookies` / `CreatedWithCookies` / `Success` all go through it.
Credential-bearing call sites: `internal/authn/handler_login.go:189,193` (MFA / password-change challenge), `:198`, `:257` (login, MFA verify), `:477` (refresh); `internal/authn/handler_register.go:150,204`; `internal/authn/handler_magic_link.go:214`.
`grep -rn "no-store"` outside tests finds it only in `internal/oauth/handler_token.go`, `handler_userinfo.go`, `service_backchannel_logout.go`, `internal/platform/apperror/oauth_error.go`, `internal/authn/handler_registration_context.go` and `internal/webui/webui.go`. `internal/platform/middleware` and `internal/server` set no `Cache-Control` for API responses.

## Impact / failure scenario
A misconfigured shared cache or a browser back/forward/disk cache can keep a copy of a response that contains a refresh credential. Today these are POST responses, which caches normally do not store, so this is hardening rather than an active leak; `GET` responses carrying personal data (profile, account) have the same gap.

## Root cause
`no-store` was added per endpoint in the OAuth package only; the shared response helper has no default.

## Recommended fix
Keeps the `{success,data,…}` envelope, the cookie-delivery behaviour and the OAuth package's own headers:
- Set `Cache-Control: no-store` (and `Pragma: no-cache` for old proxies) in `response.writeJSON`, so every API JSON response gets it by default. Public cacheable documents (discovery, JWKS, OpenAPI) are written by their own handlers with their own `Cache-Control` and are unaffected.
- If a default for all responses is not wanted, set it at least in `SuccessWithCookies`, `CreatedWithCookies` and the refresh handler.

## Acceptance criteria
- [ ] `POST /api/v1/login`, `/register`, MFA verify, magic-link verify and refresh responses include `Cache-Control: no-store`.
- [ ] Discovery, JWKS and OpenAPI responses keep their current cache headers.

## Tests to add
- `response_test.go`: `Success`/`SuccessWithCookies`/`Error` set `Cache-Control: no-store`.
- One handler test in `internal/authn` asserting the header on login success.

## Related
- AUN-008 (tokens echoed in body in cookie mode), OAU-033 (authorize JSON with codes lacks `no-store`), TOK-018 (401s omit `WWW-Authenticate`).

## Fix 2026-11-28
- `response.writeJSON` now sets `Cache-Control: no-store` and `Pragma: no-cache` unless the handler already set its own `Cache-Control`. Every `resp.*` helper (Success, SuccessWithCookies, Created, CreatedWithCookies, Error, ValidationError, HandleServiceError) goes through it, so login, MFA verify, register, magic link, refresh and profile/account GETs are covered.
- Preserved: handlers that set the header first keep it (IAM policy bundle `max-age=30`); discovery, JWKS, OpenAPI, branding and the web UI write their own responses and are unaffected.
- Tests: `TestWriteJSON_CacheControl` (response; failed before the fix), `TestLoginHandler_LoginPublic_Success` now asserts the header.
