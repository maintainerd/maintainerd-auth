# UIX-011: Console start-up is spread over five state holders and seven navigation points; make it one boot state machine and one composition root

| Field | Value |
|---|---|
| Status | 🟨 Partial (data router: createBrowserRouter with layout routes and errorElement; Redux still holds the auth/tenant boot results) |
| Type | Architecture · Maintainability |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/main.tsx`, `App.tsx`, `components/auth/{AppBootstrap,RouteGuard,ConsoleOAuthRedirect}.tsx`, `components/stepup/StepUpProvider.tsx`, `components/ErrorBoundary.tsx`, `services/api/{client,config,stepUp,oauth-session}.ts`, `store/*`, `hooks/{useAuth,useTenant,useSetup}.ts`, `pages/login/LoginPage.tsx`, `pages/auth/OAuthCallbackPage.tsx` |
| Standard | React Router data router (`createBrowserRouter`, layout routes, `errorElement`); one composition root; finite boot states |
| Found | Frontend audit 2026-12-03 |

## Summary
The owner calls the start-up spaghetti. The pieces are careful, but:
- **Boot state is in five places**: Redux `auth`, Redux `tenant`, `AppBootstrap`'s local `tenantSettled`, module globals in `client.ts` (`bootstrapSettled`, `reauthStarted`), and module globals in `stepUp.ts`/`oauth-session.ts`.
- **Seven places navigate**: `AppBootstrap`, `RouteGuard`, `ConsoleOAuthRedirect` (`window.location` ×2), `OAuthCallbackPage`, the axios interceptor (`reload`, `/login`), `logout`/`logoutAndRedirect`, and `LoginPage`, which re-runs tenant bootstrap itself.
- **Provider order is accidental**: Redux and router in `main.tsx`; Query, step-up, branding, bootstrap, error boundary, suspense in `App.tsx`. The error boundary is inside bootstrap (a boot crash is a white screen) and outside the layout (a page crash removes the shell); step-up is mounted for anonymous visitors.
- **No setup detection**: a fresh install reaches `/service-unavailable` unless someone types `/setup/tenant`.
- Production falls back silently to `https://auth.maintainerd.local` for the identity origin.

Full map with file:line: CONSOLE-AUDIT.md §2.1.

## Evidence
- `App.tsx:87-92,102,183-202` (provider and boundary order), `main.tsx:10-18`.
- `components/auth/AppBootstrap.tsx:28,42-62,79-101`; `services/api/client.ts:127,138,145-150,170-189`.
- `pages/login/LoginPage.tsx:30-37` (second tenant bootstrap); `pages/auth/OAuthCallbackPage.tsx:57-61`.
- `hooks/useSetup.ts:49-56` (setup status read only for the controlled flag).
- `services/api/config.ts:58-64` (identity origin fallback).

## Impact
Every new rule (suspended tenant, maintenance, setup required) has to be threaded through several components and module flags; the reload-loop bugs documented in the comments came from exactly this. The console and identity boot differently although they are "two faces of one product".

## Recommended fix
Target in CONSOLE-AUDIT.md §2.3. In short:
1. `app/providers.tsx`: StrictMode › Redux › QueryClient › Theme/Branding › Toaster. One file.
2. `app/router.tsx`: `createBrowserRouter` route objects; layout routes `PublicLayout`, `SessionLayout` (requires session, mounts `StepUpProvider`), `ShellLayout` (`PrivateLayout` + in-layout `Suspense`); `errorElement` on each layout (chunk-load → "new version, reload").
3. `app/boot`: `useBoot()` = one TanStack query running setup-status → tenant bootstrap → `/account`, returning a `BootState` union (`loading | setup-required | tenant-unavailable | service-unavailable | anonymous | ready`). `BootGate` is the only splash. Redux keeps session and tenant only (or is replaced by the boot query; pick one).
4. The axios client emits typed events (`session-expired`, `step-up-required`, `tenant-unavailable`); the boot layer decides navigation. The two OAuth hops stay full-page navigations.
5. Fail fast on missing runtime config in production; remove the dev proxy request logging.
6. Do the same in identity (UIX-110) from one shared runtime package, so both apps boot identically (UIX-210).

Preserves: four-state session verdict, flash-free gating, reload-loop guard, `resolveGuardRedirect`, silent `prompt=none`, no refresh credential, cookie delivery.

## Acceptance criteria
- [ ] One `BootState` value drives the splash and the first route; no module-level navigation flags remain outside the HTTP client.
- [ ] A fresh install lands on the setup wizard without typing a URL.
- [ ] A crash in any page keeps the shell and shows the error inside it; a crash during boot shows the branded error page, not a white screen.
- [ ] A production build with no identity origin configured shows a configuration error instead of using `auth.maintainerd.local`.

## Tests to add
- `bootMachine.test.ts`: every combination of setup/tenant/account results → expected `BootState`.
- `router.test.tsx`: anonymous on a protected route starts OAuth; ready on `/login` goes to `/dashboard`; a lazy chunk failure renders the reload state.

## Related
UIX-110 (identity bootstrap), UIX-210 (shared package), UIX-004, UIX-005, UIX-013, ARC-017, ARC-021.

## Fix 2026-12-04
Checked against the acceptance criteria on main (`662bc66b`, `b6fd2cbe`): one pure `BootState` (`app/boot.ts`) drives the splash and the first route; a fresh install lands on the wizard (`setup-required`); the error boundary sits outside the boot gate and keeps the shell for page crashes (UIX-013); a production build with no identity origin shows the `misconfigured` page. Added the missing router-side tests: `components/auth/RouteGuard.test.tsx` (anonymous on a protected page starts the hosted sign-in with the deep link, the landing page stays public, a signed-in user on it goes home). Left: moving `App.tsx` from `<BrowserRouter><Routes>` to `createBrowserRouter` route objects with `errorElement` per layout, and the module-level step-up handler in `services/api/stepUp.ts` — a structural change better done together with UIX-110/UIX-210.

**Tests:** `RouteGuard.test.tsx` (3), alongside the existing `app/boot.test.ts` and `AppBootstrap.test.tsx`; single fork.

**DB:** none
