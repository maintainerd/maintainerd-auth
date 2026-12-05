# TST-008: No router-wide authz route table; the first-party boundary test is a proxy that survives guard removal

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · Test quality |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/server/router.go` (`buildPublicRouter`, `buildInternalRouter`, management router), all `internal/*/routes.go` |

## Summary
Authorization in maintainerd-auth is composed at mount time. Each route's protection comes from whichever middleware sits in its chi chain:
- `JWTAuthMiddleware`
- `UserContextMiddleware`
- `PermissionMiddleware([...])`
- `RequireFirstPartyClient`
- `CSRFMiddleware`
- `RequireStepUp` / `RequireFreshStepUp`
- `RequireManagementClient`

A route mounted outside its group, or a group middleware deleted, silently drops a control.

`TestPublicAuthenticatedRoutesAreFirstPartyGuarded` exists exactly because this happened before (`AccountLinkConfirmRoute`). But it only fails when a route has **zero** middleware (`first_party_boundary_test.go:83`). Delete `router.go:282` (`cookieAuth.Use(securityMiddleware.RequireFirstPartyClient(...))`) and every self-service route still carries CSRF plus route-level JWT, so the test stays green. A third-party OAuth client the user consented to for `openid profile` could then change the user's email or password, revoke their sessions, or strip their MFA.

## Current state
- `first_party_boundary_test.go:76-81` says it itself: "Counting is a proxy; the assertion that matters is that the route was considered."
- Good patterns already exist per package, comparing middleware by function pointer: `tenant/routes_test.go:16-24,92`, `user/routes_test.go:107-119`, `iam/routes_stepup_test.go:126` (positive and negative, plus an anti-widening guard), `mfa/routes_test.go:22-62` (exact route table), `client/routes_test.go`, `dashboard/routes_permission_test.go`.
- `router_test.go:43-147` asserts the internal router mints no credentials and the public router exposes no management. That is good, but it is about paths, not chains.
- There is no single table asserting, for **every** `(router, method, path)`: authentication present, the required permission set, first-party, CSRF on cookie mutations, and step-up on sensitive mutations.
- `internal/server` is in the Codecov `ignore` list (`codecov.yml`), so this wiring is unmeasured.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | `chi.Walk` the public, internal and management routers built from `initHandlers(&Application{})` | every route appears in a checked-in golden table `testdata/route_authz.golden` (method, path, auth, permissions, first_party, csrf, step_up, mgmt_client). Any diff fails | ⬜ Todo |
| 2 | Identity check, not counting: for each self-service prefix (`/account`, `/profile(s)`, `/mfa`, `/me`, `/user-settings`, `/account-link`) | the chain contains `RequireFirstPartyClient` (via a named-middleware registry, since closures cannot be compared by pointer) | ⬜ Todo |
| 3 | Behavioural twin of case 2: on the real public router, a valid access JWT for a **third-party** client on `PUT /api/v1/account/email` | 403 from the first-party gate (fake `ClientService` resolver) | ⬜ Todo |
| 4 | Every non-GET route on cookie-auth groups | `CSRFMiddleware` present; a cookie-auth POST without `X-CSRF-Token` returns 403 | ⬜ Todo |
| 5 | Every internal (8080) route except an explicit allow-list (health, setup status, discovery) | has `JWTAuthMiddleware` + `UserContextMiddleware` + `PermissionMiddleware` | ⬜ Todo |
| 6 | Every DELETE and every role/permission/policy/client-secret mutation | carries a step-up middleware (extends the per-package tests to a global invariant) | ⬜ Todo |
| 7 | The anti-widening guard from `iam/routes_stepup_test.go` applied globally | GET routes are **not** step-up gated unless allow-listed | ⬜ Todo |
| 8 | The management router: every route requires `RequireManagementClient` | presence plus a behavioural 403 with a non-management JWT | ⬜ Todo |
| 9 | The public router never mounts an internal-only route (exists: `router_test.go:119`); the internal router never mounts `/oauth/authorize` or `/login` (exists: `:43`) | — | ✅ Done |
| 10 | The golden-table update procedure is documented: changing it requires a reviewer from security (CODEOWNERS on `testdata/route_authz.golden`) | — | ⬜ Todo |

## Harness / tooling needed
- A small named-middleware wrapper (e.g. `middleware.Named("first_party", mw)`) or a registry keyed by `reflect.ValueOf(fn).Pointer()` for the non-closure middlewares, so `chi.Walk`'s `mws` can be identified.
- Golden-file helper with a `-update` flag.

## Done when
- [ ] Deleting `router.go:282`, `:274`, or any `PermissionMiddleware` in a routes file fails a test
- [ ] The golden route table covers 100 % of mounted routes on all routers
- [ ] `internal/server` is removed from the Codecov ignore list, or the router file is measured separately (TST-023)

## Related
SECURITY-TEST-MATRIX rows 25–26; guard-mutation row 14; TST-004 (multi-issuer masking relies on this invariant), TST-023.

## Re-audit 2026-11-28
Extra evidence: the `aud == client_id` part of the first-party gate (`first_party_middleware.go:81`) can be removed with `./internal/platform/middleware/`, `./internal/server/` and `./internal/user/` all green. The test comment at `first_party_middleware_test.go:95-96` says the mismatch is rejected, but no case mints `aud != client_id`. Add to case 3: a first-party `client_id` with `aud` set to an API identifier → 403. This gate is also relevant to the external-host complaint: a credential minted with an API audience is refused on account routes by design, and nothing pins that rule.

## Fix 2026-11-28
Tests only. Added `TestRequireFirstPartyClient_RefusesTokenAddressedToAnAPI` in `internal/platform/middleware/guard_callsite_test.go`. A correctly signed token whose `client_id` IS the first-party client but whose `aud` is an API (`https://api.example.com`) gets 403 from `RequireFirstPartyClient`. The `aud == client_id` control passes. This kills M30 (the `audience != clientID` clause), which survived the re-audit in middleware, server and user.

Left open (Partial): the router-wide golden route table and every other case here (1–8, 10). This ticket is mostly a new test harness (`chi.Walk` + named-middleware registry), not a single assertion.

## Fix 2026-11-28
Not advanced. `server.NewTestRouters` (integration tag) now exposes the real routers, so a `chi.Walk` golden route table can be built over them.

## Fix 2026-11-28 (sweep 3)
Tests only. `internal/server/route_authz_table_test.go`:
- Case 1: `chi.Walk` over the public, internal and management routers into `internal/server/testdata/route_authz.golden` (390 routes: router, method, path, middleware chain). Middlewares are named by the factory that built them, which is stable whether or not the compiler inlines the factory, and under `-race -cover` (checked). Regenerate with `go test ./internal/server -run TestRouteAuthzTable -args -update-route-table`.
- Case 2/4: every self-service route (`/account`, `/profile(s)`, `/mfa`, `/me`, `/user-settings`, `/trusted-devices`, `/account-link`) has `RequireFirstPartyClient`, and every unsafe one `CSRFMiddleware`.
- Case 5: every internal route outside probes/setup/discovery has `JWTAuthMiddleware` + `UserContextMiddleware`; four reviewed exceptions (PDP and policy bundle behind `requireSelfAudience`, pre-sign-in tenant lookup behind `RequireManagementClient`) must keep their stand-in guard.
- Case 6: privilege mutations (roles, permissions, policies, rotate-secret, signing keys) need step-up; current exceptions are listed for owner review (see below) and a new one fails.
- Case 7: no GET is step-up gated. Case 8: every management route has `RequireManagementClient`.
- Guard M14 (`router.go` first-party `Use`) is in the curated mutation run; deleting it changes the golden table and fails case 2.
- Case 4's behaviour (cookie write without the CSRF header → 403) is asserted on the real router in `tests/e2e/web_surface_test.go`.

**For owner review (not asserted as bugs):** these privilege-changing internal routes are not step-up gated: `POST /api/v1/oauth/signing-keys/rotate`, `.../{kid}/compromise`, `.../{kid}/retire`, and `POST`/`DELETE /api/v1/registration_flows/{uuid}/roles` (the roles every self-signup receives). Also `DELETE /api/v1/webhook-endpoints/{uuid}` has no step-up while create/update do.

Left open: case 3 (behavioural third-party token on `PUT /account/email` on the real router), case 10 (CODEOWNERS for the golden file: the repo has no CODEOWNERS, and the security owner's handle is not known here).

## Fix 2026-12-03
Tests only. Case 3, behavioural on the real router: `tests/e2e/account_surface_test.go` `TestAccountSurface_RefusesThirdPartyTokens`. A user signs in to a third-party SPA (`app.rp-example.test`) through the real code + PKCE flow; that RP's access token, even stepped up, is 403 on `GET /api/v1/account/` and on `POST /api/v1/account/email/change`, the email is unchanged and no `user_otps` row is written. The same user's first-party (hosted login) token gets 200 on `GET /account` and reaches the email-change service (500 only because the harness has no SMTP config), which proves the refusal is about the client.

**Owner action (case 10):** add a `CODEOWNERS` entry so the security owner reviews `internal/server/testdata/route_authz.golden` and `internal/server/router.go`, e.g. `/internal/server/testdata/route_authz.golden @<security-owner>`, and turn on "Require review from Code Owners" in the ruleset. The owner's handle is not known here, so the file is not written.
