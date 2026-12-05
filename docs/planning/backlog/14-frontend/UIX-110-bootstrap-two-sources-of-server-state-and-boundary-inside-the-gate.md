# UIX-110: Bootstrap keeps server state in two places, puts the error boundary inside the gate, and does not group routes by shell

| Field | Value |
|---|---|
| Status | 🟨 Partial (Redux store still holds tenant/session; route access is path lists in resolveGuardRedirect, not handle.access on routes; no data router) |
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
