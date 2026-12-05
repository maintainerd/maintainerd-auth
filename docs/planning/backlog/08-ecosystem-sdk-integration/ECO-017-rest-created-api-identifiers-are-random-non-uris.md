# ECO-017: APIs created through REST or the console get random, non-URI identifiers (`api-xxxxxxxxxxxx`), so RFC 8707 `resource` can never target them and integrators must use the non-standard `audience` parameter

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance · Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `internal/iam/types.go`, `internal/iam/service_api.go`, `internal/oauth/api_audience.go` |
| Standard | RFC 8707 §2 (`resource` MUST be an absolute URI); RFC 9068 §3 (`aud` = resource identifier) |

## Summary
To get an access token for their backend API, a developer must register an API and request it as the audience. The REST create DTO has no identifier field. Auth always generates `api-<12 random chars>`, which the developer then has to copy into both the client and the resource server config. Auth's standards-based selector, `resource` (RFC 8707), must be an absolute URI, so it can never name such an API (`invalid_target`). Only the Auth0-style `audience` parameter works. Libraries and frameworks that support `resource` (oidc-client-ts `resource`, Spring Authorization Server clients, MSAL-style resource selection) cannot be used as-is. Auth0 and Cognito let the operator choose a meaningful URI identifier (`https://api.example.com`).

## Evidence
`maintainerd-auth/internal/iam/types.go:25-31`. There is no identifier input:
```go
type APICreateRequestDTO struct {
    Name, DisplayName, Description, Status string ...
    ServiceUUID string `json:"service_id"`
}
```
`maintainerd-auth/internal/iam/service_api.go:198-203`:
```go
idSuffix, err := crypto.GenerateIdentifier(12)
identifier := fmt.Sprintf("api-%s", idSuffix)
```
`maintainerd-auth/internal/oauth/api_audience.go:110-114`:
```go
if resource != "" {
    // RFC 8707 §2: `resource` MUST be an absolute URI without a fragment.
    u, err := url.Parse(resource)
    if err != nil || !u.IsAbs() || u.Fragment != "" {
        return "", newOAuthInvalidTarget("resource must be an absolute URI without a fragment")
```
Only the setup-window gRPC `EnsureResourceAPI` can set a URI identifier (see ECO-006).

## Impact / failure scenario
A standalone integrator protecting `https://api.other-domain.com` cannot express it as the API identifier. They must hard-code a random string in two places. If they use the standard `resource` parameter they get `invalid_target`, another of the "invalid request" class of errors. The opaque identifier also makes misconfiguration (wrong API copied) hard to spot.

## Root cause
Identifier generation was chosen to guarantee uniqueness and avoid collisions with reserved values, at the cost of standards interop and DX.

## Recommended fix
- Accept an optional `identifier` on REST create (and gRPC, see ECO-006), validated as an absolute `https://` URI (or a URN) without a fragment, unique per tenant, and immutable after first token issuance. Keep generation as the default, but generate a URN (`urn:maintainerd:api:<tenant>:<name>`) so `resource` can still name it.
- Console: show the identifier prominently with "use this as `audience`/`resource`" guidance.

## Acceptance criteria
- [ ] Creating an API with `identifier: "https://api.example.com"` succeeds; `resource=https://api.example.com` at `/authorize` and `/token` mints `aud=https://api.example.com`.
- [ ] Generated identifiers are absolute URIs.

## Tests to add
- `validation_api_test.go`: identifier format, uniqueness, and immutability.
- `api_audience_test.go`: `resource` with a generated URN resolves.

## Related
ECO-006, ECO-018. Areas 02 and 05.

## Fix 2026-11-28
Commit 85deb6b4. REST `POST /apis` and gRPC `CreateAPI` take an optional `identifier`: an absolute `https://` URI (with a host) or a `urn:`, with no fragment and no surrounding spaces, at most 255 characters, unique per tenant (409). When omitted, the generated identifier is `urn:maintainerd:api:<random12>` instead of `api-<random12>`, so RFC 8707 `resource` can name every new API. `CreateAPIRequest` gains `string identifier = 8`; only `api.pb.go` was regenerated. The seeder's own API keeps its `api-` identifier.
- Tests: `TestAPIService_Create/identifier:_chosen,_generated_and_duplicate`, `TestValidateAPIIdentifier`. They fail with the old always-generate logic (overlay).
- Not done: a console field for the identifier, and immutability after first issuance (identifiers have no update path today).
