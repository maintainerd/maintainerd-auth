# OAU-022: A tenant signing_algorithm of PS256 produces ID/access tokens that contradict discovery (RS256 only) and the JWKS `alg`

> 🔁 **Duplicate of [TOK-011](../01-tok-cross-domain/TOK-011-ps256-selectable-but-jwks-and-discovery-say-rs256.md)** (lead review 2026-10-15). Fix and track on TOK-011; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-011](../01-tok-cross-domain/TOK-011-ps256-selectable-but-jwks-and-discovery-say-rs256.md) |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/secpolicy/validation_setting.go`, `internal/oauth/service_security_policy.go`, `internal/oauth/service_token.go` (`buildIDTokenParamsWithPolicy`), `internal/oauth/handler_discovery.go`, `internal/oauth/startup_signing_key.go` |
| Standard | OIDC Discovery §3 (`id_token_signing_alg_values_supported`), OIDC Core §3.1.3.7 step 7, RFC 7517 §4.4 (`alg` on a JWK restricts its use) |

## Summary
Tenant token policy may set `signing_algorithm` to `PS256`, and both access tokens and ID tokens are then signed with PS256. Discovery always advertises `id_token_signing_alg_values_supported: ["RS256"]`, and every JWKS entry is published with `"alg":"RS256"`. Conformant RPs either reject the unexpected algorithm (openid-client/go-oidc default to the advertised/registered RS256) or refuse to use an `RS256`-tagged key to verify a PS256 signature (jose).

## Evidence
`internal/secpolicy/validation_setting.go:347-348` — `PS256` is an allowed value.
`internal/oauth/service_security_policy.go:93-95` (access token) and `internal/oauth/service_token.go:1213-1220` (ID token):
```go
params := &jwt.IDTokenParams{
    ...
    SigningAlgorithm: tokenPolicy.SigningAlgorithm,
}
```
`internal/oauth/handler_discovery.go:57` — `IDTokenSignAlgValues: []string{"RS256"}`; `:168-175` and `startup_signing_key.go:81,191` publish/persist keys with `Alg: "RS256"`.

## Impact / failure scenario
Operator enables PS256 for a tenant → every RP of that tenant fails ID-token validation ("unexpected JWT alg received, expected RS256, got PS256"); resource servers using strict JWK-alg matching reject access tokens.

## Root cause
Algorithm policy was added to the signer without updating published metadata or key `alg` attributes, and without per-client negotiation.

## Recommended fix
- Prefer OIDC client metadata: `id_token_signed_response_alg` per client (default RS256); only sign ID tokens with PS256 for clients that registered it. Keep access-token alg per resource/tenant policy.
- Advertise `["RS256","PS256"]` (and the RFC 8414 `*_signing_alg_values_supported` equivalents) when any tenant can use PS256.
- Publish the RSA key without a fixed `alg`, or publish it once per algorithm with distinct kids.

## Acceptance criteria
- [ ] With PS256 enabled, a stock openid-client RP that did not register PS256 still receives RS256 ID tokens.
- [ ] Discovery lists every algorithm the server may use for ID tokens.
- [ ] JWKS keys do not constrain verification to an algorithm the server does not exclusively use.

## Tests to add
- Token service test: tenant PS256 + client default → ID token header `alg=RS256`.
- Discovery test asserting advertised algs match signer capabilities.

## Related
OAU-030 (discovery metadata accuracy), OAU-003 (key lifecycle). Area 01 (token verification).
