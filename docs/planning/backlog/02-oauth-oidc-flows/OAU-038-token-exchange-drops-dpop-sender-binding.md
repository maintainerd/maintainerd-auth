# OAU-038: Token exchange turns a DPoP-bound subject token into an unbound bearer token

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token_exchange.go`, `internal/oauth/handler_token_exchange.go` |
| Standard | RFC 9449 §6–§7 (sender-constrained tokens), RFC 8693 §2.1 |
| Found | Re-audit 2026-11-28 |

## Summary
A DPoP-bound access token (`cnf.jkt`) is useless without its private key. The token-exchange grant validates the subject token's signature, tenant and type but never looks at `cnf`, and mints the new token without a key binding. A same-tenant client that holds the token-exchange grant can therefore turn a stolen DPoP token into a plain bearer token.

## Evidence
- `internal/oauth/service_token_exchange.go:117` validates the subject token; `:135` tenant check; `:200-238` builds options and mints — no `cnf`/thumbprint handling anywhere (grep `cnf|DPoP` in both files finds nothing).
- The code and refresh grants carry the binding (`internal/oauth/service_token.go:994-996`, `:433-458`).

## Impact / failure scenario
Attacker steals a DPoP-bound access token (log, XSS on an RP) and also controls or compromises a client in the same tenant that has `urn:ietf:params:oauth:grant-type:token-exchange`. They exchange it and get a bearer token for the user, defeating DPoP. Precondition (a token-exchange client) keeps this Low.

## Root cause
The exchange path predates DPoP support and does not treat `cnf` as part of the subject token's validity.

## Recommended fix
If the subject token carries `cnf.jkt`, require a DPoP proof on the exchange request whose thumbprint matches, and bind the issued token to that key (pass the thumbprint like `generateTokens` does). Keeps: tenant binding, actor (`act`) handling, audience validation and scope subset rules.

## Acceptance criteria
- [ ] Exchanging a DPoP-bound subject token without a proof → `invalid_grant`.
- [ ] With a matching proof → issued token has the same `cnf.jkt`.
- [ ] Bearer subject tokens behave as today.

## Tests to add
- Service tests for the three cases above.

## Related
OAU-019 (which subject tokens are exchangeable), TOK-012 (DPoP across hosts).

## Fix 2026-11-28
- The exchange handler validates a `DPoP` proof (token endpoint URL, the token endpoint's replay store, shared in `OAuthPublicRoute`). A subject token with `cnf.jkt` needs a proof over the same key (`invalid_grant` otherwise) and the issued token is bound to it (`token_type: DPoP`). Bearer subject tokens are unchanged.
- Test: `TestTokenExchange_KeepsTheDPoPBinding` (failed before the fix).
