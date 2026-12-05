# HYG-002: The published OpenAPI spec covers about 62 of ~350 routes and several of its paths do not exist

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs |
| Severity | Medium |
| Confidence | Confirmed (`grep -c '^  /' docs/openapi.yaml` = 62; Get/Post/Put/Patch/Delete registrations in `internal/*/routes.go` ≈ 350) |
| Mode | Both |
| Component | `docs/openapi.yaml`, `docs/spec.go`, `internal/server/openapi.go`, `internal/server/router.go`, `README.md` |
| Standard | OpenAPI 3.1 |
| Found | Re-audit 2026-11-28 |

## Summary
README calls `docs/openapi.yaml` the "API Reference" and the server publishes it at `/openapi.json` on all three ports, including the public internet. It documents a small fraction of the API, several of its paths 404, and it does not say which path is on which plane.

## Evidence
Wrong paths (spec line → code):
- `/identity-providers` (`docs/openapi.yaml:827,886`) → `Route("/identity_providers")` (`internal/idp/routes.go:89`).
- `/auth/login`, `/auth/register`, `/auth/forgot-password`, `/auth/reset-password`, `/auth/magic-link/send|verify` (`docs/openapi.yaml:963,996,1032,1057,1118,1145`) → mounted directly under `/api/v1` (`internal/server/router.go:232-247`; `internal/authn/routes.go:77,93,123-124,140,159`).
- `/auth/verify-email` (`:1088`) → `/email-verification/verify` (`internal/authn/routes.go:61`).
- `/auth/sms/send`, `/auth/sms/verify` (`:1187,1207`) → `/sms-login/send`, `/sms-login/verify` (`internal/authn/routes.go:169-174`).
- `/oauth/introspect` and `/oauth/register` are listed with both servers, but are control-plane only (`internal/oauth/routes.go:230-264`).
- `info.version: 1.0.0` (`docs/openapi.yaml:9`) vs release 0.1.0 (`CHANGELOG.md:8`).
- Served on public, control and management routers (`internal/server/router.go:52,155,226`).
Missing entirely: MFA admin, account/self-service, branding, email/SMS config and templates, event routes/types, IAM APIs/policies/services, security settings, IP rules, signing keys, CIBA, device verification, broker, federation/WIF, invites, setup, dashboard, management audit log.

## Impact / failure scenario
An integrator on an external host generates a client from the spec, calls `/api/v1/auth/login`, gets 404, and concludes the IdP is broken. Generated SDKs miss most of the API.

## Root cause
The spec is hand-written and nothing compares it with the chi route table.

## Recommended fix
1. Short term: fix the wrong paths above, set version 0.1.0, add path-level `servers` so each path names its plane, and mark the spec "partial" in README until complete.
2. Then: a unit test that walks the chi routers (`chi.Walk`) and fails when a route is missing from the spec or a spec path has no route.
Keeps the existing `/openapi.json` endpoint and the embed in `docs/spec.go`.

## Acceptance criteria
- [ ] Every spec path resolves to a registered route on the declared server.
- [ ] The route-table test runs in CI.

## Tests to add
- `internal/server/openapi_routes_test.go`: walk control/public routers, diff against `docs/openapi.yaml` paths.

## Related
ECO-032 (`.well-known` paths under `/api/v1` — same spec), ARC-019 (snake/kebab path mix), TST-024 (DAST uses the spec)

## Fix 2026-11-28
- `docs/openapi.yaml`: wrong paths renamed to the real routes — `/identity_providers`, `/login`, `/register`, `/forgot-password`, `/reset-password`, `/email-verification/verify`, `/magic-link/{send,verify}`, `/sms-login/{send,verify}`, `/mfa/totp/enroll`, `/mfa/webauthn/register/finish`, `/mfa/webauthn/auth/{begin,finish}`; `/tenants|roles|clients/{uuid}/status` are `put` (only users use `patch`). `info.version: 0.1.0`. Top-level `servers` is now the control plane only; every data-plane path carries `servers: *dataPlane` (8081 `/api/v1`), the `.well-known` documents `*dataPlaneRoot` (8081, no `/api/v1`). `/oauth/introspect` is on the public plane (it moved there in `edac50f7`); `/oauth/register` stays control-plane. The description says the spec is **partial**.
- Decision: `/openapi.json` is **no longer served on the public port**. It documents the control-plane admin API and is partial; 8080 and 8082 (both internal) keep it. Nothing in the repo or CI fetched it from 8081. README and `docs/features.md` say "partial, ports 8080/8082".
- Tests (`internal/server/openapi_routes_test.go`): `TestOpenAPISpecPathsAreRegisteredRoutes` matches every spec path + method against the chi router of its declared plane (failed before with 38 unregistered paths); `TestPublicRouterDoesNotServeOpenAPISpec` (failed before). `GOMAXPROCS=2 go test -p 1 -count=1 ./internal/server` → ok. The test runs in CI with the normal unit tests.
- Plan for the rest: (1) extend the test the other way — `chi.Walk` both routers and list routes missing from the spec, with an allow-list that shrinks to zero; (2) add the missing groups in order of integrator value: account/self-service, MFA (step-up, backup codes, SMS/email OTP), CIBA/device verification, federation/WIF, invites, then the admin groups (IAM APIs/policies/services, security settings, IP rules, signing keys, branding, email/SMS config, events, setup, dashboard, management audit).

## Fix 2026-11-28 (sweep)
- `docs/openapi.yaml` now lists every route of the internal (8080), public (8081) and management (8082) routers on the plane that serves it. 208 path keys were added from the router (`chi.Walk`): route, plane (path- or operation-level `servers`; a path served on several planes lists each), `security: []` for routes without `JWTAuthMiddleware`, and a step-up note for `RequireStepUp` routes. Their request/response bodies are not described yet (stated in `info.description`). Five existing paths gained their second plane or method: `/oauth/introspect` and `/mfa/webauthn/auth/{begin,finish}` (also on 8080), `POST /oauth/userinfo`, `POST /oauth/end_session`; `GET /oauth/end_session` is `security: []` (OAU-007).
- `internal/server/openapi_routes_test.go`: `TestOpenAPISpecPathsAreRegisteredRoutes` now honours operation-level and multi-entry `servers` and the 8082 router; new `TestEveryRegisteredRouteIsDocumented` walks the three routers and fails on any route missing from the spec (309 failures on the old spec). An `r.Handle` route (`/metrics`) needs only GET.
- README / `docs/features.md` no longer call the spec partial.
