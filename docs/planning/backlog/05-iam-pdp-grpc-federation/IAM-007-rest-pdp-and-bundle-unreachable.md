# IAM-007: REST POST /authorize and GET /services/me/policy-bundle reject every token that has a principal, so standalone deployments have no usable PDP

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Standalone (also affects Ecosystem REST callers) |
| Component | `internal/server/router.go`, `internal/platform/middleware/management_client_middleware.go`, `internal/client/service_client.go` (IsManagementClient), `internal/iam/routes.go`, `internal/iam/handler_authorization.go` |
| Standard | — (documented contract: docs/overview.md:272-274, docs/features/iam-authorization.md:62-77, plan/auth/README.md "PDP surface [x]") |

## Summary
Both PDP endpoints are mounted only on the internal router. That router wraps every route in `RequireManagementClient`, which accepts only tokens whose `client_id` is the seeded auth-console client. Console tokens are user tokens with no `svc` and no `sub_type=service`, so the handlers then return 401/403. Service tokens, the only tokens with a principal, are rejected by the outer middleware first. gRPC is off by default (`GRPC_ENABLED=false`), so a standalone deployment has no reachable decision or bundle endpoint at all.

## Evidence
Mounted inside the management-client guard. `internal/server/router.go:54-60, 77, 112`
```go
r.Route("/api/v1", func(api chi.Router) {
    api.Use(securityMiddleware.RequireManagementClient(application.ClientService))
    ...
    iam.ServiceRoute(api, h.service, h.authorization, ...)   // includes /services/me/policy-bundle
    ...
    iam.AuthorizationRoute(api, h.authorization)
```
The guard requires the console client. `management_client_middleware.go:64-68` together with `internal/client/service_client.go:289-299`
```go
if clientID == "" || audience == "" || audience != clientID ||
    !resolver.IsManagementClient(r.Context(), clientID) {
    resp.Error(w, http.StatusForbidden, "token is not valid for the management API")
...
return c.IsSystem && c.Name == shared.SystemClientNameAuthConsole
```
The handlers require a service principal. `internal/iam/handler_authorization.go:96-104`
```go
if claims.Service != "" { return claims.Service }
if claims.SubjectType == "service" { return claims.Sub }
return ""
```
gRPC is opt-in (`internal/platform/config/config.go:179`). No router-level test exercises either endpoint with a service token (`grep` over `internal/server/*_test.go` and `tests/`).

The docs promise this path. `docs/overview.md:272`: "their access tokens ... can fetch a scoped policy bundle from `GET /api/v1/services/me/policy-bundle`".

## Impact / failure scenario
A standalone operator who follows the docs (bind an m2m client to a service, fetch the bundle, call `/authorize`) gets 403 on every call. The ETag/304 bundle protocol and the `iam.*` webhook "re-pull your bundle" invalidation story are dead code paths on REST.

## Root cause
The management-plane audience guard (correct for console CRUD) was applied router-wide. The service-facing PDP routes were then registered under that same router instead of on a surface that admits service tokens.

## Recommended fix
- Mount `/services/me/policy-bundle` and `/authorize` on a surface that admits service tokens: the public router, or a dedicated `/api/v1/pdp` group on the internal router registered **before** `RequireManagementClient`. Gate it with JWT + `sub_type=service` + an audience check (see IAM-005).
- Add router-level tests with a real client_credentials token.
- Update docs/features/iam-authorization.md ("Management-plane placement") to match.

## Acceptance criteria
- [ ] A client_credentials token for a service-bound m2m client receives 200 from both endpoints, and 304 on a matching `If-None-Match`.
- [ ] A console user token receives 403 with "no principal".
- [ ] The endpoints remain absent for other first-party user tokens.

## Tests to add
- `router_test.go`: build the internal (or public) router with a stub `ClientService`, mint a service token, and assert 200 for bundle and authorize.
- A regression proving `RequireManagementClient` still guards `/services` CRUD.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-010](../01-tok-cross-domain/TOK-010-http-pdp-and-policy-bundle-unreachable-by-services.md)
IAM-008 (the PDP can only answer self-questions anyway), IAM-009. Area 01 (middleware chain ordering).

## Fix 2026-11-28
- New `iam.PDPRoute` mounts `GET /services/me/policy-bundle` and `POST /authorize` with `JWTAuthMiddleware` + `requireSelfAudience` (aud must equal client_id, the IAM-005 rule). `buildInternalRouter` mounts it on `/api/v1` BEFORE a `Group` that carries `RequireManagementClient` and every other route, so console CRUD is still guarded and the PDP admits service tokens.
- `ServiceRoute` no longer mounts the bundle and lost its unused `authorizationHandler` parameter; `AuthorizationRoute` is replaced by `PDPRoute`. `/authorize/` (trailing slash) is now `/authorize`; nothing in the console or SDKs called it.
- Preserved: the handlers' principal and tenant come from the token; console user tokens still get 403 "no principal".
- docs/features/iam-authorization.md placement note updated.
- Tests: `TestInternalRouterPDPAdmitsServiceTokens` (bundle 200 + ETag, 304 on If-None-Match, authorize 200, other-audience 401, console token 403 "no principal", `/services` CRUD still 403 from the management guard). The first four subtests failed before the fix (403 from the guard).

---
