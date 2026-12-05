# ECO-009: SDK and core verifiers cannot tell an access token from an ID token or back-channel logout token, so a leaked ID token works as an API bearer

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go`; maintainerd-sdk-javascript `src/verify.ts`; maintainerd `internal/platform/authz/authz.go`, `internal/grpcserver` (via the SDK verifier) |
| Standard | RFC 9068 §2.1 / §4 (`typ: at+jwt`, RS MUST check), RFC 8725 §3.11 (explicit typing), OIDC Back-Channel Logout §2.4 |

## Summary
Auth signs access tokens, ID tokens, and back-channel logout tokens with the same key and the same `iss`. An access token minted without an `audience` gets `aud = client_id`, which is exactly the ID token's (and logout token's) `aud`. Auth distinguishes them only by a private `token_type` claim; it emits no RFC 9068 `typ: at+jwt` header. Auth's own middleware explicitly rejects ID tokens as access tokens, but neither SDK verifier nor core checks token type. A resource server whose audience is the client id (the default when no API is registered) accepts ID tokens and logout tokens as bearer credentials.

## Evidence
`maintainerd-auth/internal/platform/jwt/jwt.go:486-498` (access) vs `:713-723` (ID token):
```go
"aud": audience, ... "token_type": "access_token",
...
"aud":        clientID,  ... "token_type": "id_token",
```
Default access-token audience is the client: `maintainerd-auth/internal/oauth/service_token.go:978-990` (`audience = *client.Identifier` unless an API audience is requested). Logout tokens (`jwt.go:1238-1265`) carry `aud = <client>` and no `token_type`. `generateTokenWithAlgorithm` (`jwt.go:961`) sets only `kid`, with no `typ: at+jwt`.

Auth protects itself. `maintainerd-auth/internal/platform/middleware/jwt_middleware.go:110-113`:
```go
// Validate the token AND that it is an access token. Signature plus
// sub/aud/iss/exp does not distinguish an ID token from an access token —
rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
```
The SDKs do not. `maintainerd-sdk/auth/verifier.go:48-75` (signature, iss, and aud only) and `maintainerd-sdk-javascript/src/verify.ts:34-65` (the same). Core inherits this via `maintainerd/internal/platform/authz/authz.go:80-110` (`SDKVerifyForService` → `v.Verify`).

## Impact / failure scenario
SPAs commonly forward or log ID tokens. Some apps send the ID token to their backend as "proof of login", and third-party analytics capture them. Anyone holding a user's ID token (1h TTL) can call that user's API as the user when the API's audience is the client id. Logout tokens, which are delivered to RP back-channel endpoints and logged, can be replayed the same way within their TTL.

## Root cause
Token type is conveyed by a non-standard private claim, and the SDKs never learned it. The server does not emit RFC 9068 explicit typing that standard libraries could check.

## Recommended fix
- Auth (area 01): emit `typ: at+jwt` in the header for access tokens (RFC 9068 §2.1), and keep `typ: JWT` for ID tokens and `typ: logout+jwt` for logout tokens.
- SDKs: reject unless the header is `typ == "at+jwt"` (case-insensitive, also accept `application/at+jwt`) or, during migration, `token_type == "access_token"`. Reject tokens carrying `nonce` or `events` claims.
- Core: same check (it comes for free once the SDK enforces it).

## Acceptance criteria
- [ ] Presenting a valid ID token or logout token to an SDK-guarded API returns 401.
- [ ] Access tokens carry the `typ: at+jwt` header; RFC 9068-strict libraries (e.g. Spring's `JwtTypeValidator`) accept them.

## Tests to add
- SDK tests: an ID token signed by the test key with the same iss/aud is rejected; a logout token is rejected.
- Auth jwt test: the access token header has `typ: at+jwt`.

## Related
ECO-003. Area 01 (token minting/typing).

## Re-audit 2026-11-28
Still valid, and wider than written: **refresh tokens** pass the SDK verifiers too, not only ID and logout tokens.
- `maintainerd-auth/internal/platform/jwt/jwt.go:880-893`: the refresh token carries the same `iss`, `aud = clientID`, and `token_type: "refresh_token"`, and is signed with the same key. Its lifetime is `RefreshTokenTTL`, far longer than an access token.
- `maintainerd-sdk/auth/verifier.go:48-74` and `maintainerd-sdk-javascript/src/verify.ts:34-65` never read `token_type`. When the configured audience is the client id (or no audience is set, ECO-003), a refresh token works as a bearer at the resource server. It stays valid after the access token it came with has expired or been revoked.
- `authz.Resolve` (`maintainerd-sdk/authz/startup.go:69-81`) requires an audience, so a resource server whose audience is a registered API identifier is not exposed, because refresh and ID tokens carry `aud = client_id`. The exposure is the bare `auth.Verifier` and any resource server whose audience is a client id.
- Severity note: a long-lived refresh token is a stronger credential than an ID token. Consider raising this ticket to High when it is triaged.
- Fix addition: reject every `token_type` other than `access_token` / `DPoP` (the same rule as `IsAccessTokenType`, `jwt/token_type.go:62-81`). This keeps every token that is valid today working.
- Test addition: a refresh token signed with the test key, with the same iss/aud, is rejected by both SDKs.

## Fix 2026-11-28
Checked against `maintainerd-auth/internal/platform/jwt`: auth emits no `typ: at+jwt` header (only `kid`), so the SDKs use the `token_type` claim with the same rule as `IsAccessTokenType`.
- Go `auth/verifier.go` and JS `src/verify.ts`: reject unless `token_type` is `access_token` or `DPoP`. This refuses refresh, ID and logout tokens (logout tokens have no `token_type`). JS gains `TokenVerifier.verifyIdToken()` (requires `token_type: id_token`), which `OAuthClient` now uses for ID tokens.
- Tests: Go `TestVerify/refresh_token`, `/id_token`, `/logout_token`; JS `rejects a refresh token / id token / logout token as an access token`, `verifyIdToken accepts an id token and refuses an access token`. They failed before the fix.
- Left open: auth emitting `typ: at+jwt` (area 01), and core's own verifier path.

## Fix 2026-12-02
Auth main now types access tokens `typ: at+jwt` (`jwt.go:618`); ID, refresh and logout tokens keep golang-jwt's default `JWT`.
- Go `auth/verifier.go`: refuses a token whose header `typ` is not `at+jwt` / `application/at+jwt` (RFC 9068 §4), before the signature check. The `token_type` rule stays as a second check. The test JWKS now omits `alg`, as auth's does.
- Test: `auth` `TestVerify/typ_*` (`JWT` and empty refused, `at+jwt` and `application/at+JWT` accepted); the refusals failed before the fix. JS: see the JS SDK commit for the same check.
- Left open: core's own verifier path (maintainerd).
- JS `src/verify.ts`: `verify()` refuses a header `typ` other than `at+jwt` / `application/at+jwt`; `verifyIdToken()` is unchanged. Test: `verify.test.ts` `requires the RFC 9068 typ at+jwt: typ *` (the `JWT` and missing cases failed before the fix). Test JWKS keys no longer carry `alg`, as auth's do not.
- Status stays 🟨 Partial only for core's verifier (maintainerd); both SDKs are done.

## Fix 2026-12-03
- Core needs no change. All three core paths verify through the SDK: HTTP `authz.SDKVerifyForService` → `v.Verify` (`internal/platform/authz/authz.go:82`), gRPC `grpcserver.SDKVerifyForService` (`server.go:79`), and the setup gate (`setup/handler.go:76`, which uses `httpGuard.Verify`). `go.mod` replaces `github.com/maintainerd/sdk => ../maintainerd-sdk`, so core already gets the `typ: at+jwt` and `token_type` checks. Core builds against the current SDK (checked 2026-12-03).
- When core pins a released SDK instead of the replace (ECO-023), the version must include the 2026-12-02 `typ` check.
