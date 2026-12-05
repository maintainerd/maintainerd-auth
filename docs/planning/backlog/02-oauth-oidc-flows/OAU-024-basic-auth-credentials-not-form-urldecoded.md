# OAU-024: HTTP Basic client credentials are not form-urldecoded, so spec-conformant clients fail with DCR-issued credentials

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (server-side, traced in code); client-library encoding per RFC 6749 §2.3.1 (oauth4webapi / openid-client v6 percent-encode `-` and `_`) — confirm with an Auth.js v5 client against a DCR client |
| Mode | Both |
| Component | `internal/oauth/handler_token.go` (`parseBasicAuth`), `internal/oauth/foundation.go` (`extractOAuthClientCredentials`), `internal/oauth/service_register.go` |
| Standard | RFC 6749 §2.3.1 (client_id and client_secret are `application/x-www-form-urlencoded` before Base64 in HTTP Basic) |

## Summary
RFC 6749 requires clients to form-urlencode `client_id` and `client_secret` before Base64-encoding them in the `Authorization: Basic` header, and the server to decode them. Both Basic parsers here use the decoded bytes verbatim. Dynamic Client Registration issues `client_id`/`client_secret` as base64url strings, which usually contain `-` or `_`; libraries that follow the RFC strictly (oauth4webapi — used by Auth.js v5 and openid-client v6 — encodes `-`/`_` as `%2D`/`%5F`) then present credentials the server cannot match → `invalid_client`.

## Evidence
`internal/oauth/handler_token.go:238-260`:
```go
decoded, err := base64.StdEncoding.DecodeString(auth[len(prefix):])
...
parts := strings.SplitN(string(decoded), ":", 2)
...
return parts[0], parts[1], true
```
`internal/oauth/foundation.go:91` — `r.BasicAuth()` likewise without `url.QueryUnescape`.
`internal/oauth/service_register.go:21-26,138,186` — DCR uses `crypto.GenerateRandomString` (base64url, `internal/platform/crypto/rand.go:31-37`) for both `client_id` (24 bytes) and secret (48 bytes). Console-created credentials are alphanumeric (`internal/platform/crypto/rand.go:15-25`), which is why the problem is latent there.

## Impact / failure scenario
Auth.js v5 / openid-client v6 RP registered via `/oauth/register` with `client_secret_basic` (the default) → every code exchange returns `401 invalid_client`, with no indication that encoding is the cause. Any future change to the console's secret alphabet would break all Basic-auth clients.

## Root cause
Basic credentials are treated as raw strings rather than form-encoded values.

## Recommended fix
After splitting, `url.QueryUnescape` both parts (falling back to the raw value if unescaping fails, for lenient compatibility with clients that do not encode). Apply in one shared parser used by every endpoint (see OAU-017). Optionally generate DCR identifiers from the alphanumeric alphabet as well.

## Acceptance criteria
- [ ] Basic header for `id-with_dash:sec_ret-x` encoded as `id%2Dwith%5Fdash:sec%5Fret%2Dx` authenticates.
- [ ] Unencoded alphanumeric credentials still authenticate.

## Tests to add
- `parseBasicAuth` table test with percent-encoded, `+`-encoded and raw credentials.

## Related
OAU-017 (credential extraction unification), OAU-028 (DCR clients never connected to an identity provider), OAU-034 (DCR redirect validation).

## Re-audit 2026-11-28
Server side re-confirmed unchanged: `parseBasicAuth` (`internal/oauth/handler_token.go:238-260`) and `extractOAuthClientCredentials` (`internal/oauth/foundation.go:90-95`, `r.BasicAuth()`) base64-decode without the RFC 6749 §2.3.1 form-url-decoding step. The client-library half (which libraries percent-encode) could not be checked in this re-audit (no network / no library run), so that part stays Likely. Related gap found alongside: the token endpoint accepts the secret via Basic or body for either `client_secret_basic` or `client_secret_post` (`internal/oauth/authentication.go:42-46`) — tracked under OAU-017's single-method rule.

## Fix 2026-11-28
- `parseBasicAuth` form-urldecodes both halves (RFC 6749 §2.3.1); it is now the one Basic parser for every endpoint (OAU-017).
- Test: `TestParseBasicAuth_FormURLDecodes` (failed before the fix).
