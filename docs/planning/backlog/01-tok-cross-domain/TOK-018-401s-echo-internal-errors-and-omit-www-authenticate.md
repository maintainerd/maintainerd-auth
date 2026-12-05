# TOK-018: 401 responses echo internal validation errors (including Redis/DB error text) and omit `WWW-Authenticate`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/jwt_middleware.go:105-124`; `multi_issuer_middleware.go:115-118`; `internal/platform/response/response.go:94-103`; `internal/platform/jwt/jwt.go:1115-1145` |
| Standard | RFC 6750 §3 (`WWW-Authenticate` on 401 for protected resources); RFC 9449 §7.1 (DPoP challenge); OWASP ASVS V7.4 (no internal error detail to clients) |

## Summary
`JWTAuthMiddleware`, the auth guard for every protected route, returns 401 with `details: err.Error()`. `response.Error` writes that into the body. Validation errors embed internal state, for example the unknown `kid`, the rejected issuer string, or the raw error from the Redis/DB JTI revocation lookup. The middleware sets no `WWW-Authenticate` header, so generic OAuth clients and SDKs cannot tell `invalid_token` from other failures or learn they must use the DPoP scheme. The 403s from `RequireFirstPartyClient`/`RequireManagementClient` carry no machine code (`insufficient_scope`/`invalid_token`).

## Evidence
1. `jwt_middleware.go:113-116`:
   ```go
   rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
   if err != nil {
       resp.Error(w, http.StatusUnauthorized, "Invalid or expired token", err.Error())
   ```
   Also `:121-123` (DPoP binding error text) and `multi_issuer_middleware.go:117`.
2. `response.go:99-101` copies `details[0]` into the JSON body.
3. Error sources: `jwt.go:1118` (`token parsing failed: %w`, which includes `unknown key ID: <kid>`), `:1139` (`token revocation check failed: %w`, wrapping the Redis/DB error), and the issuer allowlist error ("not a recognized issuer", per `token_type_test.go:117`).
4. Only `MultiIssuerAuthMiddleware` sets `WWW-Authenticate` (`multi_issuer_middleware.go:109, 116, 181`). `JWTAuthMiddleware` never does.

## Impact / failure scenario
- During a Redis incident, every 401 body contains internal connection errors (host/port).
- Attackers get an oracle for which `kid`s and issuers exist.
- RP libraries that rely on `WWW-Authenticate: Bearer error="invalid_token"` to trigger refresh do not refresh.

## Root cause
Development-friendly error echoing in a security boundary, and no shared helper for RFC 6750 challenges.

## Recommended fix
- Add `middleware.writeAuthChallenge(w, scheme, code, desc)`. It sets `WWW-Authenticate: Bearer realm="<issuer>", error="invalid_token"` (or `DPoP algs="RS256 ES256", error=…` for bound tokens) and writes a generic body with a stable `code`.
- Log `err` server-side with the request ID.
- Use 403 + `error="insufficient_scope"` for the first-party, management and permission guards.
- Expose `WWW-Authenticate` via CORS (TOK-012).

## Acceptance criteria
- [ ] No 401/403 body contains `err.Error()` text from the jwt, cache or DB layers.
- [ ] Every 401 from a protected route carries an RFC 6750/9449-compliant `WWW-Authenticate`.

## Tests to add
- `jwt_middleware_test`: expired, unknown-kid and revocation-store-error cases each give 401 with a generic body and a `WWW-Authenticate` header.

## Related
TOK-012.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `cce92509`).** `JWTAuthMiddleware` answers a rejected token with `WWW-Authenticate: Bearer realm="<issuer>", error="invalid_token"` (`DPoP …` for the DPoP scheme or a failed binding) and a generic body `{"code":"invalid_token","error":"Invalid or expired token"}`; the validator error goes to the log only. No credentials → `Bearer realm=…` without an error code (RFC 6750 §3.1). The multi-issuer DPoP path uses the same writer. First-party and management 403s carry `code: insufficient_scope`.
**Tests** (fail without the fix): `TestJWTAuthMiddleware_ChallengeAndGenericBody`. `TestUserInfoRoute_PostAndBearerChallenge` now accepts the no-error-code challenge for a request without credentials.
