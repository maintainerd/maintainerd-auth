# TOK-010: The HTTP PDP (POST /api/v1/authorize) and the policy-bundle endpoint are unreachable by any service principal

> 🔁 **Duplicate of [IAM-007](../05-iam-pdp-grpc-federation/IAM-007-rest-pdp-and-bundle-unreachable.md)** (lead review 2026-10-15). Fix and track on IAM-007; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [IAM-007](../05-iam-pdp-grpc-federation/IAM-007-rest-pdp-and-bundle-unreachable.md) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: with a service's m2m client_credentials token, call `POST /api/v1/authorize` on the internal port. Expect 403 `token is not valid for the management API`. |
| Mode | Standalone (fully blocked: gRPC is off by default); Ecosystem (HTTP dead, gRPC works) |
| Component | `internal/server/router.go:54-60, 77, 112`; `internal/iam/routes.go:189-192, 234-239`; `internal/iam/handler_authorization.go:69-90, 96-104`; `internal/platform/middleware/management_client_middleware.go:56-68`; `internal/client/service_client.go:289-299` |
| Standard | — (internal contract: `plan/auth/README.md:192` "PDP surface — ETag'd policy bundles + `POST /authorize` decision API") |

## Summary
`GET /services/me/policy-bundle` and `POST /authorize` only make sense for a **service principal**: they derive the principal from the `svc` claim or `sub_type=service`. Both are mounted inside the internal `/api/v1` router, which `RequireManagementClient` guards for every request carrying a token. That guard admits only tokens whose `client_id` is the seeded auth-console client with `aud == client_id`. A service's m2m token is never that, and a console user token has no service principal. Over HTTP the endpoints are therefore unreachable by anyone. The gRPC equivalents exist, but gRPC is disabled by default in standalone mode.

## Evidence
1. The router guard covers everything (`router.go:60`), including `iam.ServiceRoute` (`:77`) and `iam.AuthorizationRoute` (`:112`).
2. The guard condition (`management_client_middleware.go:64-66`):
   ```go
   if clientID == "" || audience == "" || audience != clientID ||
       !resolver.IsManagementClient(r.Context(), clientID) {
       resp.Error(w, http.StatusForbidden, "token is not valid for the management API")
   ```
   `IsManagementClient` = `c.IsSystem && c.Name == SystemClientNameAuthConsole` (`service_client.go:298`).
3. The handler requires a service principal (`handler_authorization.go:69-90`, `authorizationPrincipal` at `:96-104`). A console token gives 403 "This token has no principal to authorize".
4. gRPC is off by default (`config.go:175-179`: `CONTROL_PLANE_ENABLED`/`GRPC_ENABLED` default false). gRPC carries `GetMyPolicyBundle` and `Authorize` (`proto/maintainerd/auth/v1/service.proto:12`, `authorization.proto:8`).

## Impact / failure scenario
A standalone deployment (the owner's "own tenants" mode) registers a third-party service with an m2m client and a policy. The service has no reachable way to fetch its policy bundle or ask the PDP for a decision, so the "services enforce, auth decides" model in `plan/03-auth-and-security.md:40-60` cannot be used without enabling gRPC and mTLS.

## Root cause
Machine-plane endpoints were mounted on the human management plane, and that plane's audience guard rejects every non-console token.

## Recommended fix
- Move the policy-bundle and authorize endpoints to a dedicated machine route group, either on the public data plane (for example `/api/v1/iam/...`) or a separate machine router.
- Guard that group with a `RequireServicePrincipal` middleware: valid access token, `sub_type ∈ {service, client}` or `svc` present, `aud` = auth's own IAM API identifier, client active. Do not use `RequireManagementClient` there.
- Alternatively, exempt these two routes from `RequireManagementClient` explicitly and give them the service guard.
- Document the endpoints alongside gRPC.

## Acceptance criteria
- [ ] A service m2m token can fetch its policy bundle and get PDP decisions over HTTP in standalone mode.
- [ ] A user or console token is refused on these routes with a clear 403.
- [ ] `RequireManagementClient` still protects the human management API.

## Tests to add
- Router test: a service token on the machine routes gives 200; on management routes it gives 403.
- Handler test: `aud` mismatch gives 403.

## Related
TOK-007. See 05-iam-pdp-grpc-federation (PDP semantics, gRPC parity).
