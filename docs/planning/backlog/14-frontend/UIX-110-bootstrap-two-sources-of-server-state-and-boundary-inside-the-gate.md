# UIX-110: Bootstrap keeps server state in two places, puts the error boundary inside the gate, and does not group routes by shell

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Architecture |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/main.tsx`, `web/identity/src/App.tsx`, `web/identity/src/components/auth/AppBootstrap.tsx`, `web/identity/src/components/auth/RouteGuard.tsx`, `web/identity/src/store/*`, `web/identity/src/hooks/useAuth.ts`, `web/identity/src/hooks/useTenant.ts`, `web/identity/src/utils/clientContext.ts` |
| Standard | React Router data routers; TanStack Query as the server-state cache |
| Found | Frontend audit 2026-12-03 |

## Summary
The start-up works but is spread over Redux thunks, a module-level registry, sessionStorage, TanStack Query and two splash points. Full map and proposal: IDENTITY-AUDIT.md §1.
- The account is held in Redux `auth.account` and separately in TanStack Query `['account']` (`AccountLinkPage.tsx:19-23`, `VerifyPhonePage.tsx:26`, `ChangePasswordPage.tsx:39`).
- Tenant context is in Redux, in `clientContext.ts`'s module variable and in sessionStorage.
- Reducers infer "signed in" from "fulfilled" (root cause of UIX-101).
- `ErrorBoundary` sits inside `AppBootstrap` (`App.tsx:64-65`): a crash in the gate, guard or branding is a white screen; a failed lazy chunk after a deploy is not retried.
- `status === 'error'` renders every route, including account pages with no account (`RouteGuard.tsx:39-41`).
- Tenant failure shows "Service Unavailable" except on a hand-kept route list plus a legacy `/:tenant/login` regex with no route (`AppBootstrap.tsx:108-119`).
- 51 flat routes; access rules live in path lists inside `postAuthRoute.ts`.

## Impact
Bugs of the UIX-101 kind (two notions of "signed in"), white screens on boot errors, and a structure that differs from the console's although both should be "two faces of one product".

## Recommended fix
Adopt the structure in IDENTITY-AUDIT.md §1 (same for the console, agree with the console audit and UIX-2xx):
1. `AppProviders` → `RootErrorBoundary` (outermost; reload once on chunk errors) → `BootGate` (`useBoot()` state machine over `useTenantBootstrap` + `useSession` queries) → `RouterProvider`.
2. Server state only in TanStack Query; remove the Redux store from the identity app (both slices are server state).
3. Layout routes `AuthShell`, `ProtocolShell`, `AccountShell`, `StatusShell` with `handle.access`; `resolveGuardRedirect` stays pure and reads `handle.access`.
4. `status: 'error'` → keep the splash with a retry, not "render everything".
5. Delete the legacy regex and the unused hook functions (UIX-116).

## Acceptance criteria
- [ ] One query key holds the session; nothing else stores the account.
- [ ] A throw in boot code shows the shared error page, not a white screen.
- [ ] Route access is declared on the route, not in path lists.

## Tests to add
- `BootGate` states (booting, ready, tenant-unavailable, offline).
- Guard tests driven by `handle.access`.

## Related
UIX-101, UIX-104, UIX-111, UIX-116, UIX-208, UIX-210, and the console bootstrap finding in PARITY-MATRIX-CONSOLE.md.

## Fix 2026-12-04
No code change in this batch. Already on main (`82ff2ba1`, `b6fd2cbe`): one boot sequence and `BootState` like the console, error boundary outside the gate, account held only by the auth store, outage page in the boot shell, legacy regex and dead boot code removed. The remaining items are structural (store removal, route `handle.access`, data router) and belong with a router migration in both apps and UIX-210's shared runtime, not a cleanup pass.

**Tests:** none added (no change).

**DB:** none

## Fix 2026-12-06
The structural items are done in both apps, on one shape (console: UIX-011).

- **Store removed.** The identity app has no Redux. The tenant and the session are TanStack queries (`app/boot.ts`): `bootKeys.tenant` holds the domain bootstrap and `bootKeys.session` holds the account, and nothing else stores the account. `AppBootstrap` runs them in order (tenant, then session). A later `client_id` in the URL re-resolves the tenant in place, so the current tenant keeps rendering and no splash shows. `useAuth`'s sign-in actions (password, MFA, register, invite, forgot/reset) call the services directly. They throw the same `{message, code, retryAfter, status, responseData}` shape as before and write the session query when a session is issued. Sign-out (`endSession`) drops every per-user query, sets the session to none, and keeps the host's tenant. Before, `queryClient.clear()` also wiped data the boot had loaded. `@reduxjs/toolkit` and `react-redux` are uninstalled.
- **Data router.** `createBrowserRouter` with route objects in `app/routes.tsx`. The root layout route mounts the step-up provider, the boot gate, the route announcer and the chunk splash. The root `errorElement` is the shared branded error page (`RouteErrorBoundary`). It sits outside the gate, offers a reload for a missing chunk, and now clears on navigation.
- **Route access on routes.** Pages are grouped into pathless layout routes by who may open them. Each group declares `handle.access`: `open`, `home`, `guest`, `verify-email`, `profile-setup`, `continuation`, `authorize`, `oauth`, `session`, and `account` by default. Pages an explicit `client_id` carries without a tenant declare `handle.tenantOptional`. `resolveGuardRedirect` and `resolveBootState` stay pure and read the matched handle (`routeHandleOf`). The path lists (`AUTH_PAGES`, the status-page and end-session lists, `rendersWithoutTenant`, `needsSession`) are gone.
- **Decision.** The groups are by access, not by visual shell. The page layouts (`LoginLayout`, `AccountLayout`) are still chosen by each page. Moving them into layout routes is a visual change, and UIX-115 covers account layouts.
- **Behaviour notes.** `/end-session` now renders without a tenant, like its `/oauth/end-session` aliases. The error page now clears when the user navigates away.

**Tests:** `utils/postAuthRoute.test.ts` (34) runs every guard case through the access the real route table declares, plus checks on the declarations, `needsSession` and `tenantOptional`. `app/boot.test.ts` covers the boot state from route handles, the tenant query (host, `client_id`, client context), the session query (the four states) and `endSession`. `AppBootstrap.test.tsx` covers branding, tenant-then-session order and cache keys, the splash, outages, the tenant-optional sign-in page, and the `client_id` re-resolve without a splash. `LoginForm.passwordChange.test.tsx` (UIX-101) runs on the session query and a data router. Identity: 439 tests pass. `tsc -b --noEmit`, `npm run lint` (eslint + knip) and `npm run build` are clean.

**DB:** none
