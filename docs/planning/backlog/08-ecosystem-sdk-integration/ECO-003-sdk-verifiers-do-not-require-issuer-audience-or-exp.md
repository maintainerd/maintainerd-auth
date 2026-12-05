# ECO-003: SDK token verifiers treat `iss`, `aud` (and in JS, `exp`) as optional, and the README examples omit them, so any token the deployment ever signed passes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/verifier.go`, `sdk.go`, `README.md`; maintainerd-sdk-javascript `src/verify.ts`, `docs/configuration.md`, `docs/token-verification.md` |
| Standard | RFC 9068 §4 (RS MUST validate `iss`, `aud`); RFC 8725 §3.8/§3.9; OWASP ASVS V3.5.3 |

## Summary
Both SDKs ship a low-level verifier whose issuer and audience checks are opt-in. The Go SDK's top-level `sdk.New` builds one from `AuthJWKSURL` alone, and the Go README's headline example protects an API with only a JWKS URL. maintainerd-auth signs every token for every tenant and every client with one key under one issuer (ECO-002), so a verifier without `aud` accepts tokens minted for anybody: other apps, other tenants, self-registered end users, M2M clients, and (ECO-009) ID tokens. The JS verifier also accepts a token with no `exp` at all.

## Evidence
`maintainerd-sdk/auth/verifier.go:34-36,49-55`:
```go
// NewVerifier builds a Verifier ... issuer and
// audience are optional extra checks ("" to skip).
...
opts := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256", "ES256"})}
if v.issuer != "" { opts = append(opts, jwt.WithIssuer(v.issuer)) }
if v.audience != "" { opts = append(opts, jwt.WithAudience(v.audience)) }
```
`maintainerd-sdk/sdk.go:34-36,78-79`: `AuthIssuer // optional issuer check`, `AuthAudience // optional audience check`.

`maintainerd-sdk/README.md:30-34,55`. The documented usage never sets issuer or audience:
```go
client, _ := sdk.New(ctx, sdk.Config{ SecretAddr: "localhost:9092",
    AuthJWKSURL: "https://auth.local/.well-known/jwks.json", ... })
mux.Handle("/api/", client.Auth.Middleware(apiHandler))
```
`maintainerd-sdk-javascript/src/verify.ts:12,14,54,56-57`:
```ts
issuer?: string
audience?: string
if (typeof claims.exp === 'number' && now >= claims.exp + leeway) throw ...   // no exp → accepted
if (this.cfg.issuer && claims.iss !== this.cfg.issuer) throw ...
if (this.cfg.audience && !audienceMatches(claims.aud, this.cfg.audience)) throw ...
```
`maintainerd-sdk-javascript/docs/configuration.md:46-47` and `docs/token-verification.md:160-161` label both "optional but recommended".

The repo already knows the safe rule. `maintainerd-sdk/authz/startup.go:257-260`: "A JWKS URL without an issuer or audience check is a service that accepts any token signed by Auth for anyone … so a partial configuration is treated as no configuration." Only `authz.Resolve` enforces this; `auth.NewVerifier`, `sdk.New`, and JS `TokenVerifier` do not.

## Impact / failure scenario
A third-party API follows the Go README (`client.Auth.Middleware`). Any user who can self-register on any app hosted by the same maintainerd-auth deployment, or any M2M client in any tenant, can call that API with their own valid token and is authenticated. With `RequireScope` the attacker still needs a matching scope string, but scope values are tenant-admin-controlled (ECO-019). This is an authentication bypass across apps and tenants for every integrator who follows the docs.

## Root cause
The verifier API was designed for convenience ("optional extra checks"). Secure defaults were added later only in the higher-level `authz` package and were never backported to the primitives that external developers are pointed at.

## Recommended fix
- Go: make `NewVerifier` return an error when `issuer` or `audience` is empty. Offer an explicit, loudly named `NewVerifierInsecureNoAudience` for the rare legitimate case. Make `sdk.New` refuse `AuthJWKSURL` without both. Add `jwt.WithExpirationRequired()` and `jwt.WithIssuedAt()`.
- JS: make `issuer` and `audience` required constructor fields (throw if empty). Require `exp`. Optionally accept `audience: string | string[]`.
- Update both READMEs/docs to show issuer + audience everywhere and explain why.
- Release as a minor-breaking change with a CHANGELOG security note.

## Acceptance criteria
- [ ] `auth.NewVerifier(ctx, jwks, "", "")` and `sdk.New` with only `AuthJWKSURL` fail with a clear error.
- [ ] `new TokenVerifier({ jwksUri })` throws; a token without `exp` is rejected.
- [ ] No README or doc example constructs a verifier without issuer and audience.

## Tests to add
- Go: a table test proving that a token for audience B is rejected by a verifier for A, and that constructing without `aud` errors.
- JS: a test that a token with no `exp` is rejected, and that construction without issuer/audience throws.

## Related
ECO-002 (shared issuer/key makes `aud` the only isolation), ECO-009 (token-type confusion), ECO-019. Area 01 (server-side JWT validation).

## Fix 2026-11-28
- Go `auth/verifier.go`: `NewVerifier` returns an error unless jwksURL, issuer and audience are all set (so `sdk.New` with only `AuthJWKSURL` fails too). Parsing adds `WithExpirationRequired`, `WithIssuedAt`. `sdk.go` Config comments and the README/`sdk.go` examples now set issuer + audience.
- JS `src/verify.ts`: `issuer`/`audience` are required in `VerifyConfig` (constructor throws); a token without `exp` is rejected. Docs (`README.md`, `docs/configuration.md`, `docs/token-verification.md`, `docs/security.md`) updated.
- Preserved: `authz.Resolve` and core already pass all three, so they are unaffected. Skipped `NewVerifierInsecureNoAudience` (no caller needs it).
- Tests: Go `TestNewVerifierRequiresIssuerAndAudience`, `TestVerify/other_audience`, `/no_exp`; JS `requires issuer and audience at construction`, `rejects a token without exp`. All failed before the fix.
