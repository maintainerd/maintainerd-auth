# OAU-030: Discovery metadata advertises capabilities that do not exist and omits required members

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_discovery.go`, `internal/oauth/types.go` (`OAuthDiscoveryResponseDTO`) |
| Standard | OIDC Discovery 1.0 §3, RFC 8414 §2, OIDC CIBA Core §4, RFC 9126 §5 |

## Summary
Beyond the endpoint-host problem in OAU-002, several smaller metadata members are inaccurate, which makes libraries take paths the server does not support:
1. `request_uri_parameter_supported: true` — in OIDC Discovery this means Request Objects by reference (an RP-hosted `request_uri`), which is rejected; only PAR URNs work.
2. The OIDC document advertises `backchannel_authentication_endpoint` but omits `backchannel_token_delivery_modes_supported` (REQUIRED by CIBA Core §4); it exists only in the RFC 8414 document.
3. `scopes_supported` omits `phone` and `address`, which the server grants by default.
4. No `revocation_endpoint_auth_methods_supported` / `introspection_endpoint_auth_methods_supported`: per RFC 8414 these default to the token endpoint list (including `private_key_jwt`, `client_secret_jwt`), which `/revoke` does not support (OAU-017).
5. No `prompt_values_supported` / `backchannel_logout_supported` (accurate today only because those features are missing — keep in sync when OAU-014/OAU-021 land).

## Evidence
`internal/oauth/handler_discovery.go:47,70-74`:
```go
ScopesSupported:             []string{"openid", "profile", "email", "offline_access"},
...
RequestParameterSupported:    false,
RequestURIParameterSupported: true,
```
`internal/oauth/service_par.go:172-177` rejects any `request_uri` without the PAR prefix. `internal/oauth/types.go:209-244` has no CIBA delivery-modes member for the OIDC doc (the RFC 8414 doc sets it at `handler_discovery.go:120`). `internal/oauth/foundation.go:121-128` baseline scopes include `phone`, `address`. `handler_discovery.go:58` token-endpoint auth methods; no revocation/introspection auth-method members.

## Impact / failure scenario
- An RP library that prefers `request_uri` by reference (signed request objects hosted by the RP) sees `true`, sends it, and gets `invalid_request`.
- CIBA client libraries validating OP metadata reject the configuration (missing delivery modes).
- Clients choose `private_key_jwt` for revocation based on the default and fail.

## Root cause
Discovery is hand-maintained per field without a test tying each member to an implemented behaviour.

## Recommended fix
Set `request_uri_parameter_supported: false` (PAR is advertised separately; add `require_pushed_authorization_requests: false`); add `backchannel_token_delivery_modes_supported: ["poll"]` to the OIDC doc; derive `scopes_supported` from `baselineScopes`; publish explicit `revocation_endpoint_auth_methods_supported` matching what `/revoke` accepts; add a table-driven contract test asserting each advertised capability against the router/services.

## Acceptance criteria
- [ ] Every advertised boolean/list matches implemented behaviour (contract test).
- [ ] CIBA metadata complete in both documents.

## Tests to add
- Discovery contract test (also covers OAU-002/OAU-022 members).

## Related
OAU-002, OAU-014, OAU-017, OAU-021, OAU-022.

## Fix 2026-11-28
- `request_uri_parameter_supported` is now false (only PAR URNs work; PAR is advertised by its endpoint). The OIDC document carries `backchannel_token_delivery_modes_supported: ["poll"]`. `scopes_supported` is the default baseline (`supportedScopes()`), phone and address included. `prompt_values_supported` (OAU-014) and `backchannel_logout_supported` (OAU-021) are advertised now that they work.
- Revocation/introspection accept every token-endpoint method after OAU-017, so the RFC 8414 default for their auth methods is accurate; no explicit lists needed.
- Test: `TestDiscovery_MetadataMatchesBehaviour/*` (failed before the fix); `TestOAuthDiscoveryHandler_OIDCDocumentCompleteness` updated.
