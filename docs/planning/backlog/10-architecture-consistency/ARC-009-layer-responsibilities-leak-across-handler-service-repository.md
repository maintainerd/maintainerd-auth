# ARC-009: Layer responsibilities leak — handlers call repositories and enforce isolation, services hold HTTP handlers, transport builds services

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Architecture · Consistency · Testability |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `internal/{auditlog,user,webhook,event,dashboard,idp,client}`, `internal/server/{application,handlers,router}.go`, `internal/app/{app,services}.go` |

## Summary
Most handlers really are thin. 4,171 functions were scanned and only 4 handler functions exceed cyclomatic complexity 15. The 9-step request lifecycle in `architecture.md` is broken in a few specific, repeated ways:
- handlers hold `*Repository` fields and query them directly, sometimes to enforce tenant isolation;
- handlers pass raw GORM relation names (`"UserIdentities"`) into repositories;
- one package defines its HTTP handler and DTOs inside a `service_*.go` file;
- SAML services take `*http.Request`;
- the transport layer (`internal/server`) receives `*gorm.DB` plus 10 repositories and constructs services and repositories itself;
- the composition root constructs two handlers, even though `app.go:117` says "Handler creation is delegated to transport packages".

Each leak means a rule exists in one transport only, and the unit tests for it need HTTP plumbing.

## Evidence
A handler querying a repository, and the transport handing it the repository (`internal/auditlog/handler_management_audit_log.go:79`, `internal/server/handlers.go:150-153`):
```go
	logs, total, err := h.repo.FindPaginated(auth.Tenant.TenantID, filter)
// handlers.go
		dashboard:           dashboard.NewHandler(dashboard.NewService(application.DB)),
		auditLog:            auditlog.NewManagementAuditLogHandler(application.AuditLogRepo),
		dataErasure:         user.NewDataErasureHandler(application.DataErasureService, application.UserRepo),
```
A handler living in a service file (`internal/event/service_management.go:228-260`):
```go
type ManagementHandler struct {
…
func (h *ManagementHandler) ListEventRoutes(w http.ResponseWriter, r *http.Request) {
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
```
The reference (`internal/iam/handler_role.go`, `internal/notifier/handler_email_config.go`) decodes, validates, calls a service once, maps and responds.

## Target pattern
TARGET-ARCHITECTURE R6, R7, R1.
- Handler structs hold only service interfaces.
- Tenant isolation and throttling live in the service (ARC-001).
- Relation loading is a repository detail behind typed options.
- `internal/server` receives only services and middleware dependencies from `app.ServerApplication()` and builds handlers.
- `internal/app` builds services, never handlers.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/auditlog/handler_management_audit_log.go:16-20,58-68,79,115` | handler → repository; manual query parsing; no service in the path | ✅ Done |
| 2 | `internal/user/handler_profile.go:21,34,47` | `SetUserRepo` setter + repo lookup for tenant isolation | ✅ Done |
| 3 | `internal/user/handler_user_consent.go:17,139,211` | repo lookup + isolation in handler | ✅ Done |
| 4 | `internal/user/handler_user_trusted_device.go:19,180,231` | repo lookup + isolation in handler | ✅ Done |
| 5 | `internal/user/handler_data_erasure.go:44,92` | repo lookup in handler | ✅ Done |
| 6 | `internal/user/handler_account.go:20,113-114` | `profileRepo` in handler | ✅ Done |
| 7 | `internal/webhook/handler_delivery_history.go:40,48` | two repositories in handler, no service | ✅ Done |
| 8 | `internal/webhook/handler_replay.go:21,60-73,121,133` | middleware + handler over repositories | ✅ Done |
| 9 | `internal/webhook/handler_subscription.go:16-25` | three repositories (one is `event.EventTypeRepository`) in handler | ✅ Done |
| 10 | `internal/event/service_management.go:228-427` | HTTP handler + DTOs in a service file; imports chi + response (depguard) | ✅ Done |
| 11 | `internal/dashboard/service.go:14-83`, `handler.go` | service = raw SQL over `*gorm.DB`, constructed by transport | ✅ Done (the service holds no `*gorm.DB`: it counts through the owning services' `CountByStatus` / `CountByEventTypeSince`, and `internal/app` builds it; ARC-004 unit C part 14) |
| 12 | `internal/idp/service_saml.go:113`, `service_saml_slo.go:212`, `service_federation.go:214,234` | service API takes `*http.Request` | ✅ Done |
| 13 | `internal/client/cors_origins.go:82-94` | `*gorm.DB` queried outside a repository (built in `app/services.go:254`) | ✅ Done |
| 14 | 89 call sites passing relation names (e.g. `h.userRepo.FindByUUID(userUUID, "UserIdentities")`) | persistence detail chosen by callers, including handlers | ✅ Settled |
| 15 | `internal/server/application.go:31-33,51,55,90-108` | transport bundle exposes `DB`, `RedisClient`, 10 repositories | ✅ Done |
| 16 | `internal/server/handlers.go:150-153`, `router.go:98-102` | transport constructs services/repos (`dashboard.NewService(DB)`, `webhook.NewDeliveryHistoryRepository(DB)`) | ✅ Done |
| 17 | `internal/app/services.go:173-178`, `app.go:98-99,117` | composition root constructs two webhook handlers despite its own comment | ✅ Done |
| 18 | `internal/authn/handler_{login,register,forgot_password,email_verification,reset_password,magic_link}.go` | security-event logging + throttles in handlers (see ARC-001/ARC-002) | ✅ Settled |
| 19 | `internal/iam/handler_*.go`, `internal/notifier/handler_*.go`, `internal/tenant/handler_*.go` | decode → Validate → service → map | ✅ Done |

## How to enforce going forward
- depguard `files: **/handler_*.go` deny `gorm.io/gorm` and `platform/database` (0 violations today; keep it at 0).
- `tests/arch/handler_fields_test.go`: handler struct fields may not have a type whose name ends in `Repository`, and no `handler_*.go` may call a method on one.
- depguard `files: **/service_*.go` deny `github.com/go-chi/chi/v5` and `platform/response` (2 violations today, both in `event/service_management.go`).
- `server.Application` gets no `*gorm.DB`/`*Repository` fields (arch test on the struct).

## Related
ARC-001, ARC-002, ARC-004, ARC-011, ARC-019

## Fix 2026-12-04
- Row 1 done: the management audit-log handler reads through a new `auditlog.ManagementAuditLogReader` service, not the repository.
- Row 7 done: delivery history goes through a new `webhook.DeliveryHistoryService`, which owns the endpoint-belongs-to-tenant check (same 404 as before).
- Row 10 done: the event-route HTTP handler and its DTOs left the service file (`service_management.go` -> `service_event_route.go` + `handler_event_route.go`, DTOs in `types.go`).
- Row 16 done: `internal/server` no longer constructs a service or repository (`dashboard.NewService(DB)` and `webhook.NewDeliveryHistoryRepository(DB)` now come from `internal/app`).
- Row 15 partial: `server.Application` loses `AuditLogRepo`; `DB`/`RedisClient` stay for health checks and rate-limit middleware.
- Open: rows 2–6 (user handlers holding `UserRepository`/`ProfileRepository` for isolation checks), 8–9 (webhook replay/subscription handlers over repositories), 11 (dashboard raw SQL), 12 (SAML services take `*http.Request`), 13 (CORS resolver on `*gorm.DB`), 14 (relation-name strings), 17 (app still builds the two webhook handlers; moving them first needs services for rows 8–9), 18.

**Tests:** new `tests/arch/layers_test.go`: `TestServicesDoNotWriteHTTP` (no `service_*.go` imports chi or the response writer; 0 violations), `TestHandlersHoldNoRepositories` (10 allow-listed), `TestTransportBuildsNoServices` (0). New `service_delivery_history_test.go`. Ran `./internal/{auditlog,webhook,event,dashboard,app,server}`, `./tests/arch`. Route-authz and OpenAPI goldens unchanged (no route touched).

**DB:** none

## Fix 2026-12-06
Branch `arc-b-audit-in-tx` (with ARC-002 row 14). Row 9 is done and row 8 is partly done.
- `SubscriptionHandler` and `ReplayHandler` hold only `webhook.SubscriptionService` / `webhook.ReplayService`. The endpoint-belongs-to-tenant check, the event-type-belongs-to-tenant check and the replay fan-out moved into the services; responses, messages and the order of checks are unchanged. `ReplayHandler` no longer holds the unused delivery-history repository.
- Left on row 8: `RateLimitAndCapMiddleware` still counts endpoints through the repository. Row 17 (the composition root builds the two webhook handlers) is still open.

**Tests:** `tests/arch` `TestHandlersHoldNoRepositories` allow-list −5. The webhook handler tests run over the real services; new service tests in `internal/webhook/audit_subscription_test.go`.

**DB:** none

## Fix 2026-12-06
Branch `arc-c-dashboard-counts` (with ARC-004 row 17). Row 11 is done.
- `dashboard.Service` no longer holds a `*gorm.DB` or runs SQL. It counts through two ports in `internal/dashboard/deps.go`:
  - `StatusCounter`, served by the user, iam (services and roles), client and idp services;
  - `AuthEventCounter`, served by `authevent.AuthEventService`.
  Each owning repository holds its own query. The response, status codes and route are unchanged.
- Still open: rows 2–6, 8 (the endpoint-cap middleware), 12–14, 17 and 18.

**Tests:** `internal/dashboard/service_dashboard_test.go` (new). The repository and service tests are listed in ARC-004's Fix of the same date.

**DB:** none

## Fix 2026-12-26
- Rows 2-6: the user handlers hold no repository. The admin routes find their user through `user.AdminTargets`, erasure through `DataErasureService.RequestErasureByAdmin`, the account summary through `AccountService.Profiles`. This showed that three kinds of admin change skipped the privilege rule (IDP-049).
- Row 8: the 50-endpoint cap moved from a route middleware into `WebhookEndpointService.Create`. Same 429 and 503; the body is validated first now.
- Row 13: `client.CORSOriginRepository` holds the query; the resolver keeps the cache.
- Row 17: `internal/server` builds the two webhook handlers.
- Row 15: `ProfileRepo` and `WebhookEndpointRepo` left the bundle.

**Tests:** `TestHandlersHoldNoRepositories` has no exceptions left. `TestWebhookEndpointService_CreateCap`. The route table loses one middleware, on `POST /webhook-endpoints/`.

## Fix 2026-12-26 (row 12)
- The SAML services take the posted `SAMLResponse`, and `SAMLSingleLogoutInput` with the raw query and the form; the handler reads the request.
- The Response goes to the SAML library as XML. Its request-based entry point also resolved a `SAMLart` parameter with an outbound call, a binding our metadata does not offer.
- An SLO request with an unreadable form answers 400; it was 401.

**Tests:** `TestServicesTakeNoHTTPRequest` (architecture test, no exceptions).

## Fix 2026-12-26 (rows 14, 15, 18)
- **Row 15 done.** `server.Application` has no `*gorm.DB` and no repository. The health checks get a `DatabasePinger`; the middleware gets one-read interfaces (`ActorReader`, `FederatedProviderReader`, `AllowedAudienceReader`, `IPRestrictionRuleReader`, `dpop.NonceStore`). Health answers are unchanged.
- **Row 14 settled, no change.** No handler passes a relation name since rows 2-6. The calls left are in services, on the repositories of their own domain, where the model is known anyway. A named method per combination would add about sixty methods and hide nothing.
- **Row 18 settled, no change.** Sign-in, sign-up, reset, verification and magic links exist on one transport, the public HTTP API, so no second caller misses the throttle. The keys are made of request facts (address, token), and `TestThrottleChecksAlsoRecord` holds the rule that matters: a checked throttle also counts. Move them if gRPC ever gets one of these flows.

**Tests:** `TestTransportBundleHoldsNoStores` (architecture test, no exceptions).
