# TOK-019: APP_PUBLIC_HOSTNAME is neither validated nor normalized, and the issuer string differs between discovery, tokens, logout tokens and step-up tokens

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code). To confirm at runtime: start with `APP_PUBLIC_HOSTNAME="https://auth.example.com/"`. Expect discovery `issuer` and the token `iss` to end in `/`, the back-channel logout token `iss` to have no trailing slash, and endpoints to contain `//api/v1`. |
| Mode | Both |
| Component | `internal/platform/config/config.go:161-163`; `internal/oauth/handler_discovery.go:29, 86`; `internal/platform/jwt/issuer.go:24-29`; `internal/oauth/service_backchannel_logout.go:93`; `internal/platform/jwt/jwt.go:1001-1004`; `internal/platform/middleware/multi_issuer_middleware.go:193-199`; `internal/server/handlers.go:207`; `internal/oauth/handler_token.go:76` |
| Standard | OIDC Discovery 1.0 §3 & §4.3 (issuer is an https URL, no query/fragment, exact match); RFC 8414 §2/§3.3; OIDC Back-Channel Logout §2.6 (iss must equal the OP issuer) |

## Summary
The issuer is the one string every relying party compares byte-for-byte. It is read raw from the environment, never validated (scheme, https, trailing slash, path, whitespace), and each consumer normalizes it differently:
- discovery uses it raw;
- `TokenIssuer` trims whitespace only;
- the back-channel logout emitter trims trailing `/`;
- step-up and multi-issuer fall back to the non-URL literal `maintainerd-auth`;
- DPoP `htu` and the token endpoint concatenate paths onto it.

A small operator typo (trailing slash, missing scheme) yields a deployment where some or all compliant RPs reject tokens or logout tokens, and nothing fails at startup.

## Evidence
1. Required but unvalidated: `config.go:161-163` (`GetEnv` only checks non-empty).
2. Raw use in discovery: `handler_discovery.go:29` (`issuer := config.AppPublicHostname`). Endpoints are built as `issuer + "/api/v1/…"` (`:33-46`).
3. `issuer.go:25`: `strings.TrimSpace(config.AppPublicHostname)`.
4. `service_backchannel_logout.go:93`: `issuer := strings.TrimRight(config.AppPublicHostname, "/")`.
5. Fallback literals: `jwt.go:1001-1004` and `multi_issuer_middleware.go:193-199` (`"maintainerd-auth"`).
6. Concatenations: `handlers.go:207` (DPoP `htu`), `handler_token.go:76`.

## Impact / failure scenario
`APP_PUBLIC_HOSTNAME=https://auth.example.com/`:
- RPs fetch `https://auth.example.com//.well-known/openid-configuration`, which may 404 depending on the proxy.
- Endpoints contain `//api/v1`.
- Back-channel logout tokens carry `iss` without the slash, so every RP rejects them (iss mismatch with discovery).

`APP_PUBLIC_HOSTNAME=auth.example.com` (no scheme): discovery `issuer` is not a URL and every OIDC library refuses it.

## Root cause
There is no single canonical issuer value. Each subsystem derives its own from the raw environment value.

## Recommended fix
- Parse `APP_PUBLIC_HOSTNAME` with `url.Parse` at config load.
- Require scheme `https`; allow `http` only when `APP_ENV=development` and the host is localhost.
- Reject query and fragment, strip a trailing `/`, and fail startup on violation.
- Expose `config.Issuer()` and use it everywhere: discovery, `jwt.TokenIssuer`, logout tokens, step-up tokens, `getMaintainerdIssuer`, DPoP `htu`, and the client-assertion audience. Remove the `"maintainerd-auth"` fallbacks (unreachable because the variable is required).

## Acceptance criteria
- [ ] Startup fails on a malformed issuer, with a clear message.
- [ ] One canonical issuer string appears in discovery and in every token kind (access, ID, refresh, logout, step-up).

## Tests to add
- Config tests for the normalization and rejection cases.
- A test asserting discovery `issuer` == access/ID/logout token `iss` for inputs with a trailing slash and with whitespace.

## Related
TOK-013, TOK-012 (`htu` derivation).

## Re-audit 2026-11-28
Confirmed. Two more sites with their own rule: the issuer allowlist compares exactly when populated but trims a trailing `/` in its fallback (`internal/platform/jwt/token_type.go:199-200` vs `:205`), and the step-up challenge token uses `config.AppPublicHostname` raw (`internal/platform/jwt/jwt.go:1001-1004`). A single normalized value loaded once in config would cover all of them.

## Re-audit 2026-11-28 (from area 05)
One more issuer site with its own normalisation: the workload-identity exchange mints `iss = strings.TrimRight(config.AppPublicHostname, "/")` (`internal/federation/service_workload_exchange.go`, the `wifGenerateAccessToken` call), while every OAuth grant uses `jwt.TokenIssuer` (`internal/platform/jwt/issuer.go:24-29`, no trim). With an explicit allowlist the check is exact-match (`internal/platform/jwt/token_type.go:205-207`), so one of the two families is rejected when the hostname is configured with a trailing slash. The WIF path should call `jwt.TokenIssuer("")`.

## Fix 2026-11-28
`config.Init` validates and normalizes `APP_PUBLIC_HOSTNAME` once (`normalizeIssuer`, `internal/platform/config/config.go`): absolute URL, https (http only for localhost/`*.localhost`/loopback with `APP_ENV=development`), no query, fragment or credentials, trailing `/` stripped; startup fails otherwise with a clear message. Every consumer that reads `config.AppPublicHostname` (discovery endpoints, DPoP `htu`, token endpoint URL, logout `iss`, client-assertion audience) now gets the canonical value. Issuer sites in this lane use `jwt.TokenIssuer("")`: discovery `issuer` (both documents), step-up/login-MFA challenge tokens (the `"maintainerd-auth"` fallback is gone), the WIF exchange (`internal/federation/service_workload_exchange.go`, no more `TrimRight`), and the multi-issuer middleware (its fallback literal is gone). Left as-is in other lanes because they are now equivalent: `oauth/service_device.go`, `service_ciba.go`, `service_token_exchange.go`, `mfa/service_mfa.go` read `config.AppPublicHostname`, and the `TrimRight` calls in `idp`/`oauth` are now no-ops.
- Tests: `config` `TestNormalizeIssuer` (failed with the raw value returned); `jwt` step-up tests now expect the configured issuer instead of `maintainerd-auth`.
