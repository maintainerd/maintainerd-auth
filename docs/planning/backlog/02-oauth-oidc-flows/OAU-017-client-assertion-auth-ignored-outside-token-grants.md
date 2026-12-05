# OAU-017: private_key_jwt / client_secret_jwt are only honoured for three /token grants; revoke, PAR, device, CIBA, token-exchange and introspect ignore client_assertion

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_token.go` (`Revoke`, `Introspect`), `internal/oauth/foundation.go` (`extractOAuthClientCredentials`), `internal/oauth/handler_par.go`, `handler_device.go`, `handler_ciba.go`, `handler_token_exchange.go`, `internal/oauth/service_par.go` (`resolveAndAuthenticateClient`) |
| Standard | RFC 7523 §2.2/§3, RFC 7009 §2.1, RFC 9126 §2, RFC 8414 §2 (`*_endpoint_auth_methods_supported` default to token endpoint methods), RFC 6749 §2.3 (one auth method per request) |

## Summary
Only `Token` passes `client_assertion` / `client_assertion_type` into `authenticateOAuthClient`. `Revoke` and `Introspect` build credentials from `client_id`/`client_secret` only, and the shared `extractOAuthClientCredentials` used by PAR, device, CIBA and token exchange never reads the assertion. A client registered with `private_key_jwt` (including the setup-provisioned ecosystem control clients) therefore cannot revoke tokens or use device/CIBA/token-exchange, and `client_secret_jwt` clients must fall back to sending the raw secret. PAR goes further: it ignores the client's registered `token_endpoint_auth_method` entirely, accepts the bcrypt secret if one exists, and performs **no** authentication when a confidential client has no secret hash.

## Evidence
`internal/oauth/handler_token.go:162-165` (revoke) and `:200-203` (introspect):
```go
creds := extractClientCredentials(r, OAuthTokenRequestDTO{
    ClientID:     req.ClientID,
    ClientSecret: req.ClientSecret,
})
```
`internal/oauth/foundation.go:90-95` — `extractOAuthClientCredentials` returns only id/secret; used at `handler_par.go:42`, `handler_device.go:37,95`, `handler_ciba.go:40,64`, `handler_token_exchange.go:70`.
`internal/oauth/service_par.go:230-250`:
```go
// Verify client secret when the client has one.
if client.SecretHash != nil && *client.SecretHash != "" {
    if !clientSecretMatches(&client, creds.ClientSecret) { ... }
}
return &client, nil
```
`internal/oauth/authentication.go:217-228` lists `/api/v1/oauth/par` as an accepted assertion audience — intent that was never wired. Discovery advertises `private_key_jwt`/`client_secret_jwt` (`handler_discovery.go:58`) and no `revocation_endpoint_auth_methods_supported`, so per RFC 8414 they apply to revocation too. Setup control clients are `private_key_jwt` with `SecretHash: nil` (`internal/setup/service_setup_provision.go:163-164`, in-flight file).

## Impact / failure scenario
- Spring/openid-client RP configured for `private_key_jwt` calls `/oauth/revoke` on logout → `invalid_client: client_assertion_type must be …` → tokens stay live.
- FAPI-style PAR with `private_key_jwt` → `invalid_client` (or, for a confidential client with an authorization_code grant and no secret hash, PAR accepted with no authentication at all).
- Ecosystem control clients cannot use token exchange or revocation.

## Root cause
Two credential extractors and two authenticators exist; only the token path uses the complete one.

## Recommended fix
Single `extractClientCredentials(r)` that reads Basic, body `client_id`/`client_secret`, and `client_assertion(_type)`, rejecting requests that use more than one method; single `authenticateOAuthClient` used by token, revoke, introspect, PAR, device, CIBA, token exchange. Delete `resolveAndAuthenticateClient`. Optionally publish `revocation_endpoint_auth_methods_supported` / `introspection_endpoint_auth_methods_supported` explicitly.

## Acceptance criteria
- [ ] A `private_key_jwt` client can revoke, push PAR, start device/CIBA, poll, and exchange tokens with an assertion.
- [ ] PAR rejects a request whose auth method differs from the client's registered method, and never accepts an unauthenticated confidential client.
- [ ] A request carrying both Basic and `client_assertion` → `invalid_request`.

## Tests to add
- Handler tests for each endpoint with a signed assertion (reuse `client_assertion_security_test.go` helpers).
- PAR: confidential client without secret hash and no assertion → `invalid_client`.

## Related
OAU-024 (Basic auth decoding), OAU-029 (assertion replay guard), OAU-030 (discovery auth-method metadata).

## Re-audit 2026-11-28
Also at the token endpoint itself: `authenticateOAuthClient` accepts the shared secret from either Basic or the body for both `client_secret_basic` and `client_secret_post` (`internal/oauth/authentication.go:42-46`), so the registered method is not enforced there either; and `extractClientCredentials` silently prefers Basic and drops a body `client_assertion` when both are sent (`internal/oauth/handler_token.go:221-234`). The single-method acceptance criterion should cover `/oauth/token`, not only PAR.

## Fix 2026-11-28
- One extractor: `extractOAuthClientCredentials` reads Basic, body `client_id`/`client_secret` and `client_assertion(_type)` for every endpoint (token, revoke, introspect, PAR, device, CIBA, token exchange); `extractClientCredentials` delegates to it. A request using more than one method sets `MultipleMethods` and is refused with `invalid_request`.
- `verifyClientCredentials` (split out of `authenticateOAuthClient`) is the one check of the registered method; PAR now uses it, so a confidential client with no stored secret can no longer push unauthenticated.
- Not done: enforcing Basic-only for `client_secret_basic` and body-only for `client_secret_post`. The Go and JS SDKs post the secret in the body while `client_secret_basic` is the registration default, so enforcement would break every SDK client (shortcut comment in `authentication.go`).
- Tests: `TestPARPush_ConfidentialClientWithoutCredentialIsRefused`, `TestRevoke_PassesClientAssertion` (both failed against old code via overlay), `TestClientCredentials_OneMethodPerRequest`.

## Fix 2026-11-28 (sweep)
- Decision, no code change: the remaining item (refuse a Basic header for a `client_secret_post` client and a body secret for a `client_secret_basic` client) is not adopted. Keycloak's client-secret authenticator and Cognito both accept the secret by either transport regardless of the registered method; both SDKs post the secret in the body while `client_secret_basic` is the registration default, so enforcement would break every SDK client for no security gain (the secret is the same). Assertion-based methods (`private_key_jwt`, `client_secret_jwt`) and `none` stay enforced per client, as fixed earlier.
