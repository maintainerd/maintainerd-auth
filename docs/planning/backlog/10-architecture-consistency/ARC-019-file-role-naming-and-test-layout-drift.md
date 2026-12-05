# ARC-019: File-role, naming and test-layout conventions drift package by package

| Field | Value |
|---|---|
| Status | 🟨 Partial (DTOs outside types.go, deps.go hooks, inline mocks, capitalised locals, stutter, slog key, path casing still open) |
| Type | Consistency |
| Severity | Low |
| Confidence | Confirmed |
| Component | `internal/{dashboard,event,federation,authevent,oauth,idp,client,user,webhook,setup,mfa,notifier,iam,authn}` |

## Summary
The role-first naming scheme is followed by 17 of 20 domain packages, and receivers are uniform (`h`/`s`/`r`). The remaining drift is cosmetic but it accumulates:
- two packages ignore the role prefixes;
- DTOs are declared in 17 handler/service files instead of `types.go`;
- `foundation.go`/`deps.go` hold logic;
- helper test files use four different names;
- about 40 test files are named after a behaviour rather than the source file, outside the allowed "cross-cutting concern" case;
- 77 test files declare their own mock/fake/stub types instead of using `mock_test.go`;
- `internal/client` uses ~60 capitalised local variables;
- the stutter decision is split between packages;
- `slog` uses both `"err"` and `"error"` as the error key.

None of these is a bug by itself. Together they are what makes the codebase *feel* uncurated.

## Evidence
Capitalised locals (`internal/client/service_client.go:551,574`; 17× `Client` in that file, 19× `ClientUUID` in `handler_client.go`):
```go
	Client, err := s.clientRepo.FindByUUIDAndTenantID(ClientUUID, tenantID)
```
Role-less file names: `internal/dashboard/{handler,service}.go`. A handler inside a service file: `internal/event/service_management.go:228` (`type ManagementHandler struct`). Business logic in `foundation.go`: `internal/oauth/foundation.go` (`clientSecretMatches`, `validateClientAllowedScopes`, `validateRequestedScopesSubset`, `scopeSet`, `extractOAuthClientCredentials`).

## Target pattern
TARGET-ARCHITECTURE R5, R23, R24 and `code-structure.md`, which already state the rules. `internal/tenant` is the reference (all four helper files, `isolation_test.go` as the only concern test).

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/dashboard/handler.go`, `service.go` | no role suffix | ⬜ Todo |
| 2 | `internal/event/service_management.go:228-427`, `handler_config.go:29,68`, `helpers.go`, `*Impl` types (`eventTypeServiceImpl`, `eventRouteServiceImpl`) | handler in service file, DTOs in handler files, grab-bag file, unique `Impl` suffix | ⬜ Todo |
| 3 | `internal/federation/helpers.go` | grab-bag name | ⬜ Todo |
| 4 | `internal/authevent/service_event_constants.go` | constants file named as a service | ⬜ Todo |
| 5 | `internal/oauth/foundation.go` | business logic in `foundation.go` | ⬜ Todo |
| 6 | `internal/idp/deps.go:247,268`, `internal/client/deps.go:197`, `internal/{authn,oauth}/deps.go` (`AfterFind` hooks) | logic and GORM hooks in `deps.go` | ⬜ Todo |
| 7 | DTO structs outside `types.go`: `internal/setup/service_setup_provision.go` (9), `internal/user/{handler_user_consent,handler_account,handler_data_erasure,handler_user_trusted_device,service_user}.go`, `internal/webhook/{handler_subscription,handler_replay}.go`, `internal/iam/handler_policy_history.go`, `internal/idp/handler_federation.go`, `internal/client/handler_client_role.go` (+ `Validate` at `:21`), `internal/oauth/{handler_authorize,handler_callback,service_authorize,service_signing_key}.go`, `internal/authn/handler_account_link.go` | 37 DTO structs in 17 files | ⬜ Todo |
| 8 | `internal/idp/types.go` | 8 untagged non-wire structs in `types.go` | ⬜ Todo |
| 9 | Extra GORM models outside `model_*.go`: `internal/mfa/service_mfa.go:211`, `internal/client/service_binding.go:20`, `internal/oauth/api_audience.go:34,46` | model in service/other files | ⬜ Todo |
| 10 | Helper test names `handler_test_helpers_test.go` (authevent, federation, invite, webhook), `bootstrap_config_test_helpers_test.go` (setup), `db_mock_test.go` (notifier), `encryption_test_setup_test.go` (client, notifier, oauth, webhook) | 4 naming schemes vs `http_testhelpers_test.go`/`testhelpers_test.go` | ⬜ Todo |
| 11 | Non-mirroring, non-concern test files: `internal/authn/{service_coverage,handler_refresh}_test.go`, `internal/webhook/{handler_new,model_new}_test.go`, `internal/oauth/{model_oauth,repository_oauth,service_constructors}_test.go`, `internal/iam/service_policy_history_test.go`, `internal/user/{handler_user_admin,service_user_admin}_test.go` | named after a coverage push / aggregate | ⬜ Todo |
| 12 | 77 test files defining `type mock…/fake…/stub…` outside `mock_test.go` (oauth 17, authn 16, user 8, platform/middleware 8, idp 4, …) | inline mocks | ⬜ Todo |
| 13 | `internal/{authn,mfa,oauth,user}` missing `mock_test.go` or `mock_repos_test.go` (each has only one of the two) | split mocks | 🟨 Partial |
| 14 | `internal/client/{service_client,handler_client}.go` | ~60 capitalised locals (`Client`, `ClientUUID`, `ClientAPI`, …) | ⬜ Todo |
| 15 | Stutter: `client` 43/82, `user` 53/127, `tenant` 38/62, `webhook` 14/27 exported types stuttered; `iam`/`idp`/`authn` 0; `oauth` and `authevent` use `OAuth*`/`AuthEvent*` prefixes instead | split convention | ⬜ Todo |
| 16 | `slog` error key `"err"` (55) vs `"error"` (30) repo-wide | two keys | ⬜ Todo |
| 17 | Receivers `h`/`s`/`r` (555/577/437), acronyms all-caps | uniform | ✅ Done |

## How to enforce going forward
`gocritic captLocal`, `revive` `var-naming`, `sloglint` key rules, and a `tests/arch/files_test.go` (role allow-list, DTO-only-in-`types.go`, test-name-mirrors-source with an allow-list of concern tests).

## Related
ARC-009, ARC-015, ARC-016

## Re-audit 2026-11-28 (HYG)
Still valid. Extra naming drift not in the checklist:
- REST path prefixes mix snake_case and kebab-case on the same plane: `/identity_providers`, `/email_templates`, `/sms_templates`, `/registration_flows` vs `/webhook-endpoints`, `/ip-restriction-rules`, `/event-types`, `/security-settings`, `/management-audit-log` (`internal/*/routes.go`). The OpenAPI spec even guesses `/identity-providers` (HYG-002).
- Auth-event type strings use two vocabularies: `authn_login_success` and `iam.policy.updated` / `iam.service.policy.assigned` in the same file, plus `authn_login_successafterfail` with no separator (`internal/authevent/service_event_constants.go:30-34,63-65`).
- Typo parameter `oermissionHandler` (`internal/iam/routes.go:51`); capitalised parameter `Client *Client` (`internal/authn/service_login.go:986,1071`).
- Fix direction stays the same; renaming public paths is breaking, so pre-1.0 is the cheapest time, or document the convention and freeze it.

## Fix 2026-12-04
- Row 1 done: `dashboard/handler_dashboard.go`, `service_dashboard.go`.
- Row 2 done: handler out of the service file (ARC-009), `helpers.go` folded into `envelope.go`, `Impl` suffix dropped (`NewEventTypeServiceImpl` -> `NewEventTypeService`).
- Row 3 done: `federation/helpers.go` -> `foundation.go` (+ test).
- Row 4 done: `authevent/service_event_constants.go` -> `constants.go` (+ test).
- Row 5 done: `oauth/foundation.go` keeps aliases and glue; credential parsing -> `authentication.go`, scope rules -> `scope.go` (+ tests).
- Row 9 part: `mfa` trusted-device GORM view -> `model_trusted_device.go`.
- Row 10 done: helper test files renamed to `http_testhelpers_test.go` / `testhelpers_test.go`.
- Row 11 part: `user/{handler_user_admin,service_user_admin}_test.go`, `iam/service_policy_history_test.go`, `webhook/{handler_new,model_new}_test.go`, `authn/handler_refresh_test.go` merged into the files they test. Left: `authn/service_coverage_test.go`, `oauth/{model_oauth,repository_oauth,service_constructors}_test.go` (aggregates across many files).
- ARC-013 splits made ~15 behaviour-named test files mirror a source file.
- Open: rows 6, 7, 8, 9 (client/oauth), 12, 13, 14 (capitalised locals need type-aware renames), 15, 16 (changing slog keys changes log output), and the HYG path/event-type naming.

**Tests:** new `tests/arch/files_test.go`: `TestDomainFilesHaveHonestNames` (no role-less or grab-bag names in domains; 0 violations) and `TestTestHelperFilesUseTheSharedNames` (0). Ran every touched package plus `./tests/arch`.

**DB:** none
