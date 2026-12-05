# PLT-022: A single 10 MB request-body cap applies to every endpoint, including unauthenticated JSON credential endpoints

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go` (`mountCommonMiddleware`), `internal/platform/middleware/security_middleware.go`, `docs/operations/edge-and-security-hardening.md` |
| Standard | OWASP ASVS V12.1.1 / V13.1.x (request size limits); CWE-400, CWE-770 |

## Summary
`mountCommonMiddleware` wraps every router (internal, public, management) with `MaxBytesReader(10 MiB)`. Auth JSON bodies are a few hundred bytes. Handlers decode with `json.NewDecoder(r.Body).Decode(&req)` before validating length, and `encoding/json` buffers the whole value, so each unauthenticated login, register, reset or OTP request can make the server allocate roughly 10-20 MiB. Per-IP rate limits cap requests per minute, not concurrent in-flight bodies, and are themselves weak (PLT-011). The edge hardening doc tells operators to raise the proxy body size to 10m "to match the app", which removes the edge's own protection. The only legitimately large upload (profile picture) already applies its own tighter `MaxBytesReader`.

## Evidence
`internal/server/router.go:329`: `r.Use(securityMiddleware.RequestSizeLimitMiddleware(10 * 1024 * 1024)) // 10MB global limit`.
`internal/platform/middleware/security_middleware.go:99-107` (comment says "default 1MB for auth endpoints", but one global value is used).
`internal/user/handler_profile_picture.go:44-45`: a route-specific `MaxBytesReader(MaxProfilePictureBytes+1024)` already exists.
`docs/operations/edge-and-security-hardening.md` §1a: `proxy-body-size: "10m"   # match the app's 10MB request cap`.

## Impact / failure scenario
A few hundred concurrent slow-uploading clients (`ReadTimeout` 15 s) posting 10 MiB JSON strings to `/api/v1/login` can push the auth pods into memory pressure or OOM, a cheap pre-auth DoS against the IdP that every relying party depends on.

## Root cause
One coarse limit chosen to accommodate the largest upload instead of per-route budgets.

## Recommended fix
Set the global default to 64 KiB (or 1 MiB at most). Apply larger limits only on routes that need them (picture or logo upload). Optionally add a concurrency limiter for unauthenticated routes. Update the edge doc to recommend a small default `client_max_body_size` with per-location overrides.

## Acceptance criteria
- [ ] `POST /api/v1/login` with a 1 MiB body returns 413 without decoding.
- [ ] Profile picture and branding uploads still work at their documented maximums.
- [ ] The edge doc no longer recommends a blanket 10m.

## Tests to add
- Router-level test asserting 413 for oversized bodies on a representative public JSON route, and acceptance on the upload route.

## Related
- PLT-011 (rate limiting), PLT-008 (net/textproto memory-limit CVE).

## Fix 2026-11-28 (second pass)
Commit `96984fcb`. `mountCommonMiddleware` caps bodies at 1 MiB (was 10 MiB). `RequestSizeLimitMiddleware` gives `MaxUploadBodyBytes` (10 MiB) only to the multipart upload route, using the existing `isMultipartPath` (the profile-picture upload, which keeps its own 2 MiB `MaxBytesReader`). The edge guide now recommends `proxy-body-size: "1m"`, raised only on the upload location.
Test: `TestRequestSizeLimitMiddleware_PerRouteBudget` (a 2 MiB JSON body hits `http.MaxBytesError`; the upload path reads the same body). It failed on the old single-limit middleware. The middleware and server packages pass.
Not done:
- A JSON body over the cap returns whatever the handler's decode error maps to, not 413 from the middleware (bodies are read lazily).
- A concurrency limiter for unauthenticated routes (optional in the ticket).
