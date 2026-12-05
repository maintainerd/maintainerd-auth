# UIX-009: Navigation, buttons and routes ignore the caller's permissions; the Tenants area shows in every tenant's console

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX · Consistency |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/components/sidebar/{constants.tsx,NavMain.tsx}`, `components/navigation/FeatureSearch.tsx`, `data/features.json`, `store/auth/*`, `App.tsx` routes, row actions across `pages/**` |
| Standard | Keycloak admin console fine-grained permissions hide what you cannot do; OWASP ASVS V4.1 (server enforces, UI reflects) |
| Found | Frontend audit 2026-12-03 |

## Summary
`GET /account` returns the caller's `permissions[]`, and the store keeps them (`store/auth/extra-reducers.ts:24`). Nothing reads them: every admin sees every menu, button and route and finds out from a 403 toast, often after a step-up prompt. The Tenants menu and feature-search entry appear in regular tenants' consoles, although listing tenants is root-IT only (MTN-004) and the owner's rule (UIX-099) is that a tenant console never reveals other tenants.

## Evidence
- `grep -rn "hasPermission\|permissions.includes" web/console/src` → nothing; `hooks/usePermissions.ts` is the permission **catalog** API, not a check.
- `components/sidebar/constants.tsx:117-123` (Tenants item, unconditional); `data/features.json:189-193` (feature search).
- `services/api/auth/types.ts:41` (`permissions: string[]` on the account).

## Impact
Wasted step-up ceremonies, confusing 403s, and a regular tenant admin who can see that a Tenants area exists (and, with the switcher, a list of other tenants).

## Recommended fix
1. `usePermission(name)` / `useCan(...names)` over `state.auth.permissions`, with the backend's wildcard rules (`resource:*`) mirrored in one helper; plus `isRootTenant` from the tenant bootstrap (`is_system`).
2. Nav items, feature-search entries and route objects declare `requires: ['tenant:read']` and `rootOnly: true` where relevant; the sidebar and search filter on them; a `RequirePermission` route element renders the forbidden state (UIX-004) on direct URL entry.
3. Row actions and primary buttons use `useCan` to hide (not disable) actions the caller can never take.
4. Tenants: visible only on the root tenant to `tenant:read` holders (UIX-099).
5. Keep the backend authoritative; refresh permissions after role changes to oneself (refetch `/account`).

Preserves: backend enforcement, the existing nav structure and feature search.

## Acceptance criteria
- [ ] A regular tenant's console has no Tenants menu, search entry or reachable route.
- [ ] An admin without `client:create` sees no "Create client" button; a direct visit to `/clients/create` shows the forbidden state.
- [ ] One helper decides; no page reads `permissions` directly.

## Tests to add
- `useCan.test.ts`: exact, wildcard and missing permissions.
- `AppSidebar.test.tsx`: items filtered by permissions and root flag.
- Route test: forbidden state on a guarded route.

## Related
MTN-004, UIX-099, UIX-008, UIX-004, UIX-006.

## Fix 2026-12-04
- `lib/access.ts`: one table of route patterns → required permissions (any-of, exact names, matching `PermissionMiddleware`; the backend has no wildcards) and `rootOnly` (Tenants, signing keys). `hooks/useAccess.ts`: `useCan`, `useCanAccess`, `useAccessContext` (permissions from `/account`, root from the tenant bootstrap). No page reads `permissions` directly.
- Sidebar, Create menu, feature search and every listing's "New" button (11 listings, branding themes, tenants) show only what the caller may open. `PrivateLayout` renders `ForbiddenState` inside the shell on direct entry to a refused path.
- Backend stays authoritative; nothing is relaxed.
- `test/utils.tsx` `renderWithProviders` now wraps a Redux store (`createTestStore`, a full root admin by default; `permissions`/`isRootTenant` to test denial).
- Tests: `lib/access.test.ts` (any-of, CRUD mapping, root-only, hubs, open paths), `PrivateLayout.test.tsx` (sidebar filtering, forbidden state on `/clients/create` without `client:create`).
- Not done: row-level actions inside detail pages (edit/delete buttons) are still shown and refused by the server; follow-up with `useCan` per action.
