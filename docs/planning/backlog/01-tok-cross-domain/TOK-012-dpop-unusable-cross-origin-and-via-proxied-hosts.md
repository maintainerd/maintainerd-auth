# TOK-012: DPoP cannot be used from a browser SPA on another origin, nor through the same-origin proxied hosts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: from a registered `cors_origin_uri`, a browser `fetch` to `/api/v1/oauth/token` with a `DPoP` header fails preflight ("Request header field dpop is not allowed by Access-Control-Allow-Headers"). |
| Mode | Both |
| Component | `internal/platform/middleware/cors.go:66-68`; `internal/oauth/handler_token.go:76, 135`; `internal/platform/dpop/nonce.go:96`; `internal/server/handlers.go:200-208` |
| Standard | RFC 9449 §4.1/§4.3 (`htu` must match the request URI), §8–9 (`DPoP-Nonce` header the client must read); Fetch/CORS (`Access-Control-Allow-Headers`, `Access-Control-Expose-Headers`) |

## Summary
DPoP is advertised (`dpop_signing_alg_values_supported`) and per-client `dpop_required` exists. Browser SPAs are the main beneficiaries of DPoP, yet they cannot use it:
1. CORS does not allow the `DPoP` request header, so every cross-origin DPoP call dies at preflight.
2. No response headers are exposed, so JS can never read `DPoP-Nonce` (or `WWW-Authenticate`) to complete the nonce dance.
3. The expected `htu` is hardcoded to `APP_PUBLIC_HOSTNAME + path`, so proofs from the same-origin proxied hosts never match. Those hosts are the identity tenant subdomains proxying `/api/` and the console's `/public-api/` rewrite.

A `dpop_required` SPA client therefore cannot obtain tokens at all.

## Evidence
1. `cors.go:66-68`:
   ```go
   w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
   w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Request-ID, X-Session-ID, X-Token-Delivery")
   w.Header().Set("Access-Control-Max-Age", "3600")
   ```
   There is no `DPoP` header and no `Access-Control-Expose-Headers` anywhere (grep).
2. Nonce delivery uses a response header: `handler_token.go:135` and `dpop/nonce.go:96` (`w.Header().Set("DPoP-Nonce", …)`).
3. Fixed `htu`: `handler_token.go:76` (`requestURL := config.AppPublicHostname + "/api/v1/oauth/token"`) and resource side `handlers.go:207` (`func(r *http.Request) string { return config.AppPublicHostname + r.URL.Path }`). A browser on `acme.identity.auth.example.com` (nginx `local.conf:295-305` proxies `/api/`) signs `htu=https://acme.identity…/api/v1/…`, which never equals the API host. The console's `/public-api/` prefix is stripped before the router (`local.conf:138-149`), so the path differs too.

## Impact / failure scenario
An external SPA registered with `dpop_required=true` cannot complete `/oauth/token`. With `dpop_required=false`, it cannot use DPoP-bound tokens from the browser at all. First-party apps cannot adopt DPoP through their same-origin proxy.

## Root cause
The CORS header lists predate DPoP, and `htu` is computed from a single configured host instead of the request's effective public URL.

## Recommended fix
1. Add `DPoP` to `Access-Control-Allow-Headers`. Add `Access-Control-Expose-Headers: DPoP-Nonce, WWW-Authenticate` (and `Retry-After` if useful).
2. Compute the expected `htu` from the effective public URL: trusted `X-Forwarded-Proto`/`X-Forwarded-Host` (the same trusted-proxy rule as `ResolveRequestTenantTrusted`), validated against an allowlist of this deployment's public hosts (`APP_PUBLIC_HOSTNAME`, identity/console frontend hosts and their tenant subdomains, `APP_PRIVATE_HOSTNAME`), and the original path before proxy prefix rewrites (forward it as `X-Forwarded-Prefix`). Alternatively, accept any `htu` whose origin is in that allowlist and whose path matches.
3. Document the DPoP requirements for SPAs.

## Acceptance criteria
- [ ] A browser SPA on a registered origin completes a DPoP token request, including a `use_dpop_nonce` retry, and calls a protected endpoint with `Authorization: DPoP`.
- [ ] A DPoP proof created against the identity tenant host validates.
- [ ] A proof with an `htu` on a foreign host is still rejected.

## Tests to add
- `cors_test`: preflight with `Access-Control-Request-Headers: dpop` is allowed; `Expose-Headers` contains `DPoP-Nonce`.
- `dpop` binding test: `htu` built from the trusted forwarded host passes; untrusted forwarded host gives the canonical host only; foreign host is rejected.

## Related
TOK-017 (CORS model). See 02-oauth-oidc-flows (DPoP nonce gate).

## Fix 2026-11-28
CORS part only (with TOK-017): `internal/platform/middleware/cors.go` now allows the `DPoP` request header and exposes `DPoP-Nonce` and `WWW-Authenticate`. Test: `TestCORSMiddleware_AllowsDPoP`. Left open: `htu` for proxied/tenant hosts (oauth/dpop area).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (`htu` for proxied hosts, branch `worktree-agent-a0cc963cf0d85887d`, commit `1853b914`).** `middleware.DPoPPublicURL(r, path)` returns `<scheme>://<request host><path>` when the request host is one of this deployment's frontend hosts (`shared.ResolveTenantHost`: the identity/console host or a tenant subdomain, which proxy `/api/` same-origin and keep `Host`), else `APP_PUBLIC_HOSTNAME + path`. The token endpoint, token exchange and the resource-side binding use it, so a SPA on a tenant host can present a valid proof.
**Test:** `TestDPoPPublicURL` (new helper; fails to build without it).
**Left open.** The console's `/public-api/` rewrite changes the path; matching it needs the original prefix (`X-Forwarded-Prefix`) from the proxy.

## Fix 2026-11-28 (sweep 4)
- The single-binary console mounts the data plane at `/public-api/` with the prefix stripped; `internal/webui` now sets `X-Forwarded-Prefix: /public-api` on that mount and deletes any client-sent value on every mount. `middleware.DPoPPublicURL` adds the prefix to `htu` only when the request host is a frontend host (the existing trust condition) and the prefix is a plain path (no `//`, `..`, `?`, `#`, `\`, spaces). So a console proof for `https://<console>/public-api/api/v1/…` is accepted.
- Dev: the `maintainerd-dev` nginx `location /public-api/` needs `proxy_set_header X-Forwarded-Prefix /public-api;` (other repo).
- Tests: `TestDPoPPublicURL` (prefixed console host, untrusted API host, `//evil` refused), `TestBuildSPA_APIMountAndStrip` (header set). Both fail on the old code.
