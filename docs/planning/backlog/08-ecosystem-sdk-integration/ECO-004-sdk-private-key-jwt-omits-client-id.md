# ECO-004: Both SDKs' `private_key_jwt` credentials omit `client_id`, so auth refuses every token request they make

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; core fixed the identical bug in its private copy on 2026-08-24) |
| Mode | Both |
| Component | maintainerd-sdk `tokensource.go` (`PrivateKeyJWT`); maintainerd-sdk-javascript `src/credentials.ts` (`privateKeyJwt`) |
| Standard | RFC 7523 §2.2 / RFC 7521 §4.2 (`client_id` OPTIONAL but RECOMMENDED; this AS requires it) |

## Summary
maintainerd-auth looks up the client from the `client_id` form parameter before it parses the assertion, and returns `invalid_client: client_id is required` when the parameter is absent. Both SDK implementations of the RFC 7523 credential send only `grant_type`, `client_assertion_type`, and `client_assertion`. Every M2M integration using the SDKs' recommended credential (private_key_jwt, "the method core uses") therefore fails at the first token request. Core hit this, fixed it in its own private token source (commit `92d9ce5`), and the SDKs were never updated. maintainerd-agent still uses the broken SDK path.

## Evidence
`maintainerd-auth/internal/oauth/authentication.go:20-23`:
```go
func authenticateOAuthClient(db *gorm.DB, creds OAuthClientCredentials) (*Client, *apperror.OAuthError) {
    if creds.ClientID == "" {
        return nil, apperror.NewOAuthInvalidClient("client_id is required")
```
(`extractClientCredentials`, `handler_token.go:221-233`, takes `ClientID` only from Basic auth or the `client_id` form field, never from the assertion.)

`maintainerd-sdk/tokensource.go:133-137`:
```go
form := url.Values{
    "grant_type":            {"client_credentials"},
    "client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
    "client_assertion":      {assertion},
}
```
`maintainerd-sdk-javascript/src/credentials.ts:80-84` uses the same three fields and no `client_id`.

`maintainerd/internal/authctrl/token.go:93-110` (core's private copy):
```
// client_id IS REQUIRED IN PRACTICE ... Auth is one of them: it refuses the request outright with
// invalid_client / "client_id is required" before it looks at client_assertion at all.
// Omitting it made every control-plane token mint fail with 401 ...
"client_id": {t.identity.ClientID},
```
`git log`: core `92d9ce5 2026-08-24 fix(authctrl): send client_id with the client assertion, or every mint is refused`. The last maintainerd-sdk commit is `e544f93 2026-08-22`.

Consumer still affected: `maintainerd-agent/cmd/agentd/bootstrap.go:280-284` calls `sdk.PrivateKeyJWT(...)`.

The unit tests miss it. `maintainerd-sdk-javascript/src/credentials.test.ts:37-55` checks the assertion shape but not the form fields. The Go SDK has no test for `PrivateKeyJWT`.

## Impact / failure scenario
Every external Go or Node service that follows the SDK README for M2M (`sdk.PrivateKeyJWT` / `privateKeyJwt`) gets `sdk: token endpoint rejected: invalid_client: client_id is required` on every call. The agent's production credential path to core is broken (see ECO-005).

## Root cause
The SDK was written against the RFC (where `client_id` is optional) rather than against auth's behaviour, and there are no contract tests (ECO-027). The fix landed in a core-private copy instead of the shared library.

## Recommended fix
- Add `client_id` to the form in both SDKs, using the same value as the assertion `iss`/`sub`.
- Server-side hardening (area 02): when `client_id` is absent but a `client_assertion` is present, derive the client from the unverified assertion `iss`/`sub`, then verify. That is RFC 7521-compliant behaviour.
- Make core's `authctrl` use the fixed SDK credential, or move it into maintainerd-kit, so there is one implementation.

## Acceptance criteria
- [ ] Both SDKs send `client_id` with `client_assertion`.
- [ ] A contract test against a real auth (compose) mints a private_key_jwt token through each SDK.
- [ ] maintainerd-agent mints successfully with `AGENT_CLIENT_PRIVATE_KEY_FILE`.

## Tests to add
- Go: `PrivateKeyJWT` test with an `httptest` server asserting `client_id`, `client_assertion_type`, `aud`, `iss == sub == client_id`.
- JS: extend `credentials.test.ts` to assert the form contains `client_id`.

## Related
ECO-005 (agent→core), ECO-027 (contract tests), ECO-031 (duplicate implementations in core). Area 02 (client authentication).

## Fix 2026-11-28
- Go `tokensource.go` and JS `src/credentials.ts`: the private_key_jwt form now sends `client_id` (the same value as assertion `iss`/`sub`).
- Tests: Go `TestPrivateKeyJWTSendsClientID` (new `tokensource_test.go`, httptest server that refuses without `client_id`, and checks the assertion iss/sub/aud); JS `privateKeyJwt signs a valid RFC 7523 client assertion` now asserts `client_id`. Both failed before the fix.
- Left open: server-side derivation of the client from the assertion, the compose contract test, and checking maintainerd-agent mints (outside the SDK repos).

## Fix 2026-11-28 (sweep)
- Server-side derivation: `extractOAuthClientCredentials` (`internal/oauth/foundation.go`), the one credential reader for token, revoke, introspect, PAR, device and CIBA, now takes `client_id` from the client assertion's `sub` when the request has no `client_id` (RFC 7521 §4.2, RFC 7523 §3). The `sub` only selects the client; the signature and `iss`/`sub` are then verified against that client (`authentication.go`). An explicit `client_id` is kept and must still match the assertion.
- Test: `TestClientCredentials_ClientIDFromAssertionSubject` (fails without the change).
- Left open (outside maintainerd-auth): the compose SDK↔auth contract job and the maintainerd-agent mint.

## Fix 2026-12-03
- Nothing left in this ticket. The SDK sends `client_id` (`TestPrivateKeyJWTSendsClientID`), and auth also derives it from the assertion's `sub`.
- The compose contract check now exists as live contract tests in both SDKs (ECO-027). The Go one mints with `PrivateKeyJWT` when `MAINTAINERD_CONTRACT_PKJWT_CLIENT_ID` and `_KEY_FILE` are set.
- The maintainerd-agent mint builds on this SDK through its local `replace`, so it sends `client_id`. Its remaining failure (no audience, no gateway permission) is ECO-005.
