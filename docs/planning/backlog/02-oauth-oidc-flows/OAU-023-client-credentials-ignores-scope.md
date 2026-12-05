# OAU-023: client_credentials ignores the requested scope and issues machine tokens with no scope claim

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeClientCredentials`, in-flight file), `internal/client/client_matrix.go` |
| Standard | RFC 6749 §4.4.2 / §3.3 / §5.1 (`scope`), RFC 9068 §2.2.3 (`scope` claim) |

## Summary
`exchangeClientCredentials` never reads `req.Scope`: the token is minted with an empty scope, the response has no `scope`, and no `invalid_scope` is ever returned. Authorization for machine tokens is carried only in the proprietary `permissions` claim. Yet the client matrix *requires* every `client_credentials` client to declare `allowed_scopes` ("an empty list permits every scope, which is unbounded for a machine credential") — scopes that are then never used.

## Evidence
`internal/oauth/service_token.go:575-676`; scope is hard-coded empty at `:643`:
```go
accessToken, err := oauthTokenGenerateAccessTokenWithOptionsContext(
    ctx,
    subject,
    "", // no user scope for m2m
```
Return value (`:670-675`) has no `Scope`. `internal/client/client_matrix.go:115-123` requires non-empty `allowed_scopes` for `client_credentials` clients.

## Impact / failure scenario
- Spring Security resource server (`SCOPE_*` authorities from `scope`/`scp`), ASP.NET `RequireScope`, Kong/Envoy JWT scope filters: every m2m token has zero scopes → 403 on scope-protected routes.
- A client requesting `scope=reports:read` with a typo receives a token anyway instead of `invalid_scope`.
- Operators configure `allowed_scopes` believing they bound the credential; they bound nothing at issuance.

## Root cause
M2M authorization was moved to `permissions` without keeping the OAuth `scope` contract.

## Recommended fix
Validate `req.Scope` with `validateClientAllowedScopes` (default to the client's full allowed set when absent, per RFC 6749 §3.3), stamp it into the token `scope` claim and the response `scope`, and keep `permissions` as an additional claim. Optionally intersect API permissions with requested scopes when `audience` is an API.

## Acceptance criteria
- [ ] `scope` omitted → token/response carry the client's allowed scopes.
- [ ] Requested subset → token carries exactly that subset; scope outside allow-list → `invalid_scope`.
- [ ] `permissions` behaviour unchanged.

## Tests to add
- Service tests for omitted, subset and disallowed scope on client_credentials.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [ECO-018](../08-ecosystem-sdk-integration/ECO-018-client-credentials-drops-requested-scope.md)
OAU-027 (permissions claim semantics). Area 05 (IAM permissions model).

## Fix 2026-11-28
- `exchangeClientCredentials` validates `scope` against `allowed_scopes` (`invalid_scope` outside it), defaults to the whole allow-list when omitted, and stamps it into the token `scope` claim and the response. `permissions` unchanged.
- Test: `TestClientCredentials_Scope/*` (all failed before the fix).
