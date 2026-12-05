# HYG-006: Console and identity SPAs export ~55 functions, hooks, service objects and types that nothing imports

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (token scan over `src/`: the exported name occurs only at its own declaration; test files counted separately and noted) |
| Mode | Both |
| Component | `web/console/src/{services/api,hooks,lib,utils}`, `web/identity/src/{utils,services/api}` |
| Standard | — |
| Found | Re-audit 2026-11-28 |

## Summary
Both apps keep exports that no module imports. The biggest pattern: every console API module exports its functions individually **and** bundles them in an `xService` object; the app imports only the named functions, so 11 service objects are dead. Unused hooks for event-route create/update/delete sit next to a page that only lists and toggles. ESLint runs (`"lint": "eslint ."`) but nothing checks for unused exports.

## Evidence
Console (`web/console/src/`):
- Unused aggregate service objects: `services/api/policies/index.ts:165` `policyService`, `auth/index.ts:198` `authService`, `api/index.ts:111` `apiService`, `identity-providers/index.ts:191` `identityProviderService`, `webhooks/index.ts:116` `webhookService`, `registration-flows/index.ts:210` `registrationFlowService`, `clients/index.ts:367` `clientService`, `setup/index.ts:74` `setupService`, `permissions/index.ts:111` `permissionService`, `tenants/index.ts:176` `tenantService`, `services/index.ts:135` `serviceService`; `services/api/client.ts:356` `apiClient`.
- Unused hooks: `hooks/useEventRoutes.ts:27,35,46,58` (`useEventRoute`, `useCreateEventRoute`, `useUpdateEventRoute`, `useDeleteEventRoute`; `pages/event-routes/EventRoutesPage.tsx:13` imports only `useEventRoutes`, `useToggleEventRoute`), `hooks/useSetup.ts:122` `useCompleteSetup`, `hooks/useAuthEvents.ts:32` `useAuthEventCount`, `hooks/usePermissions.ts:75,130`, `hooks/useTenantMembers.ts:30`.
- Unused functions/consts: `services/api/auth-events/index.ts:6` `exportAuthEvents`, `lib/webauthn.ts:27` `serializeCredential`, `lib/validations/regex.ts:3,34,101`, `lib/validations/setupSchema.ts:177`, `utils/samlMetadata.ts:16`, `lib/branding/authUiTemplates.ts:137`, `pages/branding/templates/brandingNavigation.ts:8`; test-only in prod files: `lib/branding/loginPageContent.ts:972,1015`.
- Unused types: `services/api/users/types.ts:364,384`, `auth/types.ts:53`, `registration-flows/types.ts:31`, `permissions/types.ts:63`, `lib/validations/{userSchema.ts:74, policySchema.ts:92,93, setupSchema.ts:211}`, `lib/branding/loginPageContent.ts:110`.

Identity (`web/identity/src/`):
- `utils/clientContext.ts:79` `rememberClientId`, `:131` `requireClientId`; `services/api/public-client/index.ts:13` `fetchPublicClient`; `services/api/auth/index.ts:378` `authService`; `services/api/client.ts:365` `apiClient`; types `services/api/auth/types.ts:85,89,96`, `services/api/tenants/types.ts:208`.

## Impact / failure scenario
Two ways to call each API (named function vs `xService.fn`) invite drift; unused hooks look like supported UI. Bundle size is unaffected after tree-shaking, so this is maintainability only.

## Root cause
Scaffolding generated both export styles; nothing flags unused exports.

## Recommended fix
Delete the listed exports (keep the named functions the app uses). Add `knip` (or `ts-prune`) as a dev-only check in each app's `lint` script with an allow-list for intentional public helpers. Before deleting the event-route hooks, confirm with the owner that create/edit of event routes in the console is not planned; if it is, keep them and file the UI work instead. No runtime behaviour changes.

## Acceptance criteria
- [ ] `knip` (or equivalent) reports no unused exports in either app, or only allow-listed ones.

## Tests to add
- None beyond the lint check.

## Related
ARC-017 (web apps duplicate data-access patterns), ARC-018 (Go dead code)

## Fix 2026-11-28
- Removed (each name grepped across `web/console/src` and `web/identity/src`, tests included — only the definition matched; no local left unused): the 11 console `xService` objects (`policyService`, `authService`, `apiService`, `identityProviderService`, `webhookService`, `registrationFlowService`, `clientService`, `setupService`, `permissionService`, `tenantService`, `serviceService`), identity `authService`, `apiClient` in both apps, identity `rememberClientId`, `requireClientId`, and the whole `services/api/public-client` module (`fetchPublicClient`, `PublicClient`).
- Kept for an owner decision: `useEventRoute`/`useCreateEventRoute`/`useUpdateEventRoute`/`useDeleteEventRoute` (event-route create/edit may be planned), `useCompleteSetup`, `useAuthEventCount`, `exportAuthEvents` (the backend export route exists). `serializeCredential` is used by identity. The unused types/consts list and the `knip` lint step were not done.
- Not type-checked: no `node_modules` here (no npm per the RAM rule). The removals are self-contained deletions of unreferenced exports.

## Fix 2026-11-28 (sweep)
- Not changed: removing hooks/types and adding knip needs a type-check run (no npm in this sweep). The TEN-023 commit removed the console's dead `createProfile` setup client.

## Fix 2026-12-04
`knip` 6.46.1 added to both apps' `npm run lint` (dev-only; vendored `src/components/ui` ignored); both report zero unused files, exports, types and dependencies. Console: see UIX-015. Identity: deleted `src/types/status.ts`, `FormSetupCard`, `countryOptions`, the unused `patch()` HTTP helper, `RefreshTokenRequest`/`RefreshTokenResponse`/`LogoutRequest`/`PaginatedResponse`, duplicate default exports (`AppBootstrap`, `RouteGuard`, `PasswordRequirements`) and unused barrel re-exports; two pre-existing react-refresh lint errors fixed (`currentConsents` moved to `pages/account/data/currentConsents.ts`, `isChunkLoadError` un-exported). Left: the three owner-decision items.

**Tests:** `npm run lint` (eslint + knip) passes in both apps; identity suites for touched areas green (190 tests); `tsc -b --noEmit` clean in both.

**DB:** none

## Fix 2026-12-05
The last three owner-decision items are decided (D6):
- **Event routes get console CRUD.** The Event Routes tab (`web/console/src/pages/event-routes/EventRoutesPage.tsx`) lists the tenant's routes in the shared `ResourceListing`: search by event key, a status filter, and sort and paging run client-side over the one API response (`useEventRoutesList`). Row actions (`components/EventRouteActions.tsx`) edit, enable/disable and delete, gated by `event-route:update|delete`. New Route and edit use `form/EventRouteForm.tsx`: create picks an event type that has no route yet, edit toggles `enabled`. Routes `/event-routes/create` and `/event-routes/:routeId/edit` have access rules `crud("/event-routes", "event-route")` in `lib/access.ts`. `useEventRoute`, `useCreateEventRoute`, `useUpdateEventRoute` and `useDeleteEventRoute` are now used; `useToggleEventRoute` (the old type-toggle page) was deleted.
- **`useAuthEventCount`.** The backend `GET /auth-events/count` exists, so the hook feeds the dashboard's "Failed sign-ins (24h)" tile with lockouts to date (`authn_login_lock`). It is only queried when the admin holds `auth_event:read`.
- **`useCompleteSetup` deleted.** The wizard calls `completeSetup` directly from `useSetupAdmin`; nothing used the hook.
- All `@public` HYG-006 tags are gone; `npm run lint` (eslint + knip) is clean in both apps.

**Tests:** `hooks/useEventRoutes.test.tsx`, `pages/event-routes/EventRoutesPage.test.tsx`, `pages/event-routes/form/EventRouteForm.test.tsx`, `pages/dashboard/DashboardPage.test.tsx`, event-route rules in `lib/access.test.ts`. Console: 189 files / 1357 tests green. Identity: 62 / 387 green. tsc, lint and build are clean in both apps.

**DB:** none
