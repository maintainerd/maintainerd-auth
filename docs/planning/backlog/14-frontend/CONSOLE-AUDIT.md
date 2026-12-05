# Console frontend audit

Frontend audit 2026-12-03 of `maintainerd-auth/web/console` (React 19.2, Vite 7, TypeScript 5.9, Tailwind 4, Redux Toolkit 2, TanStack Query 5, React Router 7, Radix, axios). 582 source files and 150 test files under `src/`. Paths are relative to `web/console/src/` unless stated.

Method: reading and grep. Nothing was built, type-checked or run. The backend parity results are in [PARITY-MATRIX-CONSOLE.md](PARITY-MATRIX-CONSOLE.md); the tickets are UIX-001…UIX-021, plus the owner's UIX-099.

Owner requirement folded in (UIX-099): each console is one tenant's console. The top-nav `TenantSwitcher` goes. Root IT reaches another tenant through Tenants → tenant details, which shows that tenant's console and login URLs with copy and "open in new tab". Anything else that lists or switches tenants outside the tenant pages follows the same rule (§4.6).

---

## 1. What is good and must be kept

- **Credentials stay out of JavaScript.** The access, ID and refresh credentials are httpOnly cookies (`services/api/oauth/index.ts:145-153`). The console asks for no refresh credential, by design (`services/api/client.ts:152-169`). Only a non-secret client-id marker is in `localStorage` (`services/api/oauth-session.ts:11-31`), and the PKCE flow is in `sessionStorage` (`utils/oauthFlow.ts:52-77`).
- **Flash-free gating.** The session verdict has four states (`unknown | authenticated | anonymous | error`, `store/auth/types.ts`). Nothing renders before it is known (`components/auth/AppBootstrap.tsx:64-86`). The reload-loop guard is solid (`services/api/client.ts:121-189`).
- **Open-redirect guard.** `safeReturnTo` (`utils/oauthFlow.ts:12-14`) rejects `//` and `/\`.
- **Silent renew** checks the message origin and source (`services/api/oauth/index.ts:90-93`).
- **Step-up bridge.** One single-flight ceremony shared by concurrent requests (`services/api/stepUp.ts:37-46`).
- **One detail shell, one list skeleton, one empty state.** `components/details/DetailLayout.tsx`, `ListSkeleton.tsx`, `EmptyState.tsx` are used by most detail pages.
- **Lazy routes.** Every page is code-split (`App.tsx:19-83`). Vendor chunks are split (`vite.config.ts`). No production source maps.

The recommendations below keep all of this.

---

## 2. Initialization and bootstrap

### 2.1 Map

| Step | Where | What it does |
|---|---|---|
| 1 | `index.html:11` | Loads `/config.js` (`window.__ENV__`) synchronously. No inline first-paint style, so the page is blank white until the bundle runs. |
| 2 | `main.tsx:10-18` | `StrictMode` → Redux `Provider` → `BrowserRouter` → `App`. CSS imports. |
| 3 | `services/api/config.ts:32-74` | Module-load time: computes `API_CONFIG` from `import.meta.env.DEV`, `window.__ENV__`, build env, then a hard-coded `https://auth.maintainerd.local` fallback for the identity origin (`:58-64`). |
| 4 | `services/api/client.ts:11-14,74-79` | Module-load time: axios instance; dev-only debug import; module globals `reauthStarted`, `bootstrapSettled` (`:127,138`). |
| 5 | `App.tsx:87` | `QueryClientProvider` (the client is a module singleton with global toasting `lib/queryClient.ts:40-45`). |
| 6 | `App.tsx:88` | `StepUpProvider` registers a module-global handler (`components/stepup/StepUpProvider.tsx:20-28`, `services/api/stepUp.ts:18-30`). Mounted **above** bootstrap, so it is live on public routes too. |
| 7 | `App.tsx:89` | `ConsoleBrandingProvider` applies the tenant theme from Redux (`components/theme/ConsoleBrandingProvider.tsx:10-21`). |
| 8 | `App.tsx:90` → `components/auth/AppBootstrap.tsx:31-37` | `initializeAuth()` → `queryClient.clear()` + Redux thunk `initializeAuthAsync` → `GET /account` (`hooks/useAuth.ts:31-38`, `store/auth/actions.ts:18-24`). |
| 9 | `AppBootstrap.tsx:42-62` | Unless the path starts with `/setup`, `initializeFromHost()` → `GET /tenant?domain=<host>` (`hooks/useTenant.ts:35-43`); local `tenantSettled` state. |
| 10 | `AppBootstrap.tsx:79-82` | Tells the axios module the verdict (`setBootstrapSettled`). |
| 11 | `AppBootstrap.tsx:84-101` | Splash until both settle; `Navigate` to `/service-unavailable` on `error` or a missing tenant. |
| 12 | `App.tsx:91-92` | `ErrorBoundary` and `Suspense` sit **inside** bootstrap and **outside** `PrivateLayout`. |
| 13 | `components/auth/RouteGuard.tsx:17-44` | Unauthenticated on a protected path → `ConsoleOAuthRedirect` (silent iframe, then a visible redirect, `components/auth/ConsoleOAuthRedirect.tsx:12-39`). Otherwise `resolveGuardRedirect` (`utils/postAuthRoute.ts:94-135`). |
| 14 | `pages/auth/OAuthCallbackPage.tsx:22-61` | Code exchange, `refreshAccount()`, navigate. Any failure → `/no-access`. |
| 15 | `pages/login/LoginPage.tsx:30-37` | Re-runs tenant bootstrap itself when the tenant is missing. |
| 16 | `services/api/client.ts:170-189,209-218` | Any later 401 → reload or `/login` (`window.location`). |
| 17 | `App.tsx:191-202` | `ToastContainer`, inside `StepUpProvider`, `theme="light"` fixed. |

### 2.2 Judgement

The pieces are individually careful (the comments explain real bugs that were fixed). The structure is what reads as spaghetti:

1. **Boot state lives in five places.** Redux `auth.status/isInitialized`, Redux `tenant`, local `tenantSettled` state (`AppBootstrap.tsx:28`), module globals in `client.ts` (`bootstrapSettled`, `reauthStarted`), and module globals in `stepUp.ts` and `oauth-session.ts`. No single value says "where is the app in its start-up".
2. **Seven places decide navigation.** `AppBootstrap` (service-unavailable), `RouteGuard` (OAuth redirect, `resolveGuardRedirect`), `ConsoleOAuthRedirect` (`window.location.replace` ×2, `:30,37`), `OAuthCallbackPage` (`/no-access`), the axios interceptor (`reload`, `/login`), `logout()` and `logoutAndRedirect()` (`services/api/auth/index.ts:28-31,97-111`), and `LoginPage` re-bootstrapping.
3. **Provider order is accidental.** Redux and the router are in `main.tsx`, Query in `App.tsx`. Step-up and branding wrap bootstrap; the error boundary is inside it, so a crash during bootstrap is a white screen. Toasts are inside step-up.
4. **No setup detection.** A fresh install has no tenant; bootstrap fails the tenant lookup and protected routes go to `/service-unavailable` (`AppBootstrap.tsx:99-101`). The wizard is reachable only by typing `/setup/tenant`. `getSetupStatus` is used only for the controlled-mode flag (`hooks/useSetup.ts:49-56`).
5. **Error states are not modelled.** `tenant_unavailable`, `maintenance_mode` and RFC 6749 callback errors all collapse into "anonymous", "no access" or "service unavailable" (UIX-004, UIX-005).
6. **Dead boot API surface.** Five tenant thunks (`store/tenant/actions.ts:9-35`) and four `useAuth` helpers (`checkAuth`, `getProfile`, `updateProfile`, `clearAuthError`) are only defined; `API_ENDPOINTS.AUTH.LOGIN/REGISTER/FORGOT_PASSWORD/LOGIN_MFA_*` belong to the identity app (`services/api/config.ts:91-108`).
7. **Comments as history.** Long "this used to…" narratives (`client.ts:129-137,195-199,211-216`, `AppBootstrap.tsx:64-78`) instead of an ADR (ARC-021).

Standard practice: one composition root for providers; one boot state machine with a typed result; a data router (`createBrowserRouter`) with layout routes for guards and `errorElement` per layout; navigation only from the router, except the deliberate full-page OAuth hops.

### 2.3 Recommended structure (one)

Keep the behaviour (cookie-only credentials, no refresh credential, silent `prompt=none`, flash-free gating, the reload-loop guard, `resolveGuardRedirect`). Change the shape:

```
src/
  main.tsx                    createRoot(<AppProviders><RouterProvider router={router}/></AppProviders>)
  app/
    providers.tsx             StrictMode › Redux › QueryClient › Theme/Branding › Toaster › StepUpProvider
    router.tsx                createBrowserRouter([...]) — route objects, lazy(), errorElement per layout
    boot/
      bootMachine.ts          pure: (setup, tenant, session) → BootState
      useBoot.ts              one useQuery(['boot']) running setup-status → tenant → account
      BootGate.tsx            the only splash; renders by BootState
    guards/
      RequireSession.tsx      layout route: anonymous → ConsoleOAuthRedirect
      RequirePermission.tsx   element wrapper reading account.permissions (UIX-009)
    errors/
      RouteError.tsx          errorElement: chunk-load, 404, 403, 5xx, inside the shell
  features/<domain>/          api.ts · hooks.ts · schemas.ts · components/ · pages/   (clients, users, tenants, …)
  shared/
    api/                      http client, ApiError, error codes, step-up bridge, csrf
    ui/                       app-level compositions over @maintainerd/ui
    lib/                      datetime, format, url helpers
```

`BootState` is one discriminated union:

```ts
type BootState =
  | { phase: 'loading'; message: string }
  | { phase: 'setup-required' }
  | { phase: 'tenant-unavailable'; reason: 'suspended' | 'inactive' | 'maintenance' | 'unknown' }
  | { phase: 'service-unavailable' }
  | { phase: 'anonymous'; tenant: TenantBootstrap }
  | { phase: 'ready'; tenant: TenantBootstrap; account: AccountEntity }
```

Rules:
- Only `BootGate` shows the full-screen splash. In-app lazy loads use an in-layout skeleton (`Suspense` inside `PrivateLayout`'s `<main>`).
- Only the router navigates. The interceptor raises typed events (`session-expired`, `step-up-required`, `tenant-unavailable`) and the boot layer reacts. The two OAuth hops stay full-page navigations on purpose.
- Server state is TanStack Query only; Redux keeps `session` (account, permissions) and `tenant` (bootstrap) and nothing else. Or drop Redux and keep both in the boot query; either is standard. Do not keep both for the same data.
- The step-up provider mounts inside `RequireSession`, so it exists only for a signed-in admin.
- The same skeleton is shared with `web/identity` through `@maintainerd/ui` (see §3 and UIX-2xx), so both apps boot the same way.

Ticket: UIX-011.

---

## 3. Loading, error and empty states

### 3.1 Inventory

| Kind | Where | Look |
|---|---|---|
| Full-screen splash | `components/layout/AppLoadingScreen.tsx:20-49`, used by bootstrap (`AppBootstrap.tsx:85`), `Suspense` (`App.tsx:92`), OAuth redirect (`ConsoleOAuthRedirect.tsx:41`, "Redirecting to sign-in"), callback (`OAuthCallbackPage.tsx:63`, "Completing sign-in") | Brand lockup (56 px icon) + `Loader2` + "{message}…", `bg-background`. No `role="status"`/`aria-live`. Before the tenant resolves it shows "Maintainerd" defaults, then the tenant brand: the brand flips mid-boot. |
| Detail skeleton | `components/details/DetailLayout.tsx:64-89` | Card with avatar + 6 fields + a 64-unit block. Used by the detail pages. |
| List skeleton | `components/details/ListSkeleton.tsx:4-18` | 3 bordered rows. Used in about 25 tabs (users, clients, webhooks, policies, members…). |
| Settings view skeletons | `pages/security/{mfa,lockout,token,threat-detection,registration,session-management,password-policies}/*ViewPage.tsx:~36-60`, `pages/messaging/{email,sms}/*DeliveryPage.tsx:56-57` | Each page hand-builds its own skeleton block (same pattern copied 9 times). |
| Table loading | `components/data-table/*` (via `Skeleton`) | Row skeletons. 68 files use `Skeleton`. |
| Button busy | `components/form/FormSubmitButton.tsx:29`, `components/dialog/DeleteConfirmationDialog.tsx:100` | `Loader2` spinner + text. |
| Odd busy icons | `pages/registration-flows/details/components/AssignRegistrationFlowRolesDialog.tsx:212` (spinning `Plus`), `pages/clients/details/components/ConnectProviderDialog.tsx:187`, `pages/identity-providers/details/components/ConnectClientDialog.tsx:192` (spinning `Link2`) | A rotating plus or chain icon instead of the standard spinner. |
| Text busy | `pages/security/ip-restrictions/components/IpRuleDialog.tsx:158`, `pages/users/details/components/ProfileFormDialog.tsx:299` ("Saving..."), step-up "Preparing verification…" (`StepUpDialog.tsx:127`) | Text only, three ellipsis spellings ("...", "…"). |

| Kind | Where | Look |
|---|---|---|
| Root error boundary | `components/ErrorBoundary.tsx:44-65` | Hand-rolled `<button>` with inline classes, no brand lockup, sits outside `PrivateLayout` so the whole shell disappears. A failed lazy chunk after a deploy lands here as "Something went wrong". |
| Detail error | `DetailLayout.tsx:91-118` | "X not found" for **every** error (403, 5xx included). |
| Full pages | `pages/no-access/NoAccessPage.tsx`, `pages/service-unavailable/ServiceUnavailablePage.tsx`, `pages/not-found/NotFoundPage.tsx` | `LoginLayout` card with a coloured icon disc (`bg-amber-100`, `bg-destructive/10`, `bg-muted`: raw palette for one, tokens for the others). |
| 404 inside the shell | `App.tsx:183` renders `NotFoundPage` inside `PrivateLayout` | A full-height login card (`min-h-svh`, `LoginLayout.tsx:36-38`) inside the app's content area: looks like a different app. |
| Toasts | `App.tsx:191-202`, `hooks/useToast.ts`, `lib/queryClient.ts:26-29,40-45` | react-toastify, bottom-right, `theme="light"` in dark mode. Every failed query/mutation toasts globally **and** most call sites toast again in `catch` (e.g. `pages/tenants/components/TenantActions.tsx:99-104`, `pages/settings/components/MembersSettings.tsx:104-106`): two toasts per failure. |
| Empty states | `components/details/EmptyState.tsx:9-31`, about 30 call sites | Consistent. Members uses it for errors too ("Failed to load members", `MembersSettings.tsx:141-147`). |

### 3.2 Why it "looks like different apps"

Within the console the splash is one component. The differences the owner sees are:
1. **Console vs identity splash.** Identity's `AppLoadingScreen` (`web/identity/src/components/layout/AppLoadingScreen.tsx`) uses the `auth-page-background`, `identity_logo_label`, a centred lockup, `role="status" aria-live="polite"`, and reads branding from the store. The console's uses `bg-background`, `logo_label`, a 56 px icon, no live region, and receives branding as a prop (so it shows defaults first).
2. **Error and 404 screens** switch layout family (login card inside the shell; a bare hand-styled boundary).
3. **Four busy idioms** (spinner, spinning domain icon, text, skeleton copies).
4. **Blank white first paint** before JS (`index.html` has no inline background) and a light toast theme in dark mode.

### 3.3 Target

One set, shared with identity through `@maintainerd/ui` (cross-app tickets UIX-2xx):
- `AppSplash` (full screen, boot only, live region, branding from one source, no flip: show the neutral mark until the tenant is known, never a different brand).
- `PageSkeleton` variants: `detail`, `list`, `settings-view`, `table`. The nine settings-view copies become one.
- `Spinner` for buttons only (`FormSubmitButton`, dialogs).
- `ErrorState` with kinds `not-found | forbidden | unavailable | chunk-reload | unknown`, rendered **inside** the current layout; the full-page variant uses the same component in `AuthLayout`.
- One toast rule: global for queries only; mutations toast at the call site (or the reverse), never both. Toaster theme follows the app theme.
- An inline first-paint background in `index.html` that matches the splash.

Tickets: UIX-012, UIX-013 (console wiring). The shared pieces are owned by the cross-app tickets: UIX-208 (one loading language and splash), UIX-207 (busy buttons, spun icons, "Saveing…"), UIX-209 (themed toasts), UIX-205 (dark mode), UIX-202 (semantic colour tokens), UIX-210 (both apps consume `@maintainerd/ui`).

---

## 4. Consistency and code quality

### 4.1 Folders and files
- `pages/<domain>/{details,form,components}` and `hooks/use<Domain>.ts`, `services/api/<domain>/{index,types}.ts` are consistent, kebab-case folders, PascalCase components, co-located tests.
- Exceptions: loose `services/api/{mfa,notifier,oauth-session,stepUp,debug}.ts` beside resource folders; `pages/settings/components` holds only tenant-member components used by `pages/tenants/details` (`pages/tenants/details/components/TenantMembers.tsx:2`); `components/dialog/CreateTenantDialog.tsx` is used only by the switcher being removed (UIX-099).
- God components: `pages/branding/templates/form/BrandingForm.tsx` 3449 lines, `pages/clients/form/ClientAddOrUpdateForm.tsx` 1390 lines with 30 `useState` and no react-hook-form, `lib/branding/loginPageContent.ts` 1035 lines.

### 4.2 Data fetching
- TanStack Query for server state (`hooks/use*.ts`), Redux Toolkit thunks for `auth` and `tenant`, raw axios in three places (`services/api/oauth/index.ts:150`, `services/api/auth/index.ts:103`, `services/api/auth-events/index.ts:18-20` uses `window.open`). No RTK Query (TanStack Query is the de facto standard here; keep it).
- Three service styles (ARC-017): one `createResourceApi` (`services/api/users/index.ts:39`), `unwrap` in about six, hand-rolled `success && data` in about 28.
- 123 page files import from `@/services`, 112 of them type-only; 11 call services directly (e.g. `pages/clients/details/components/ClientCredentials.tsx`, `pages/messaging/sms/SMSDeliveryPage.tsx`).
- Global error toasting is in `lib/queryClient.ts:40-45`; call sites toast again (§3).

### 4.3 Forms and validation
- react-hook-form + yup in 32 forms (good). Two big forms do not use it (`ClientAddOrUpdateForm`, `BrandingForm`).
- The "map server field errors to form fields" block is copied in at least 10 forms (`pages/security/*/…ConfigPage.tsx:~90-99`, `PolicyAddOrUpdateForm.tsx:159`, `UserAddOrUpdateForm.tsx:164`, `TenantAddOrUpdateForm.tsx:155-173`).
- Client-side rules drift from the server: IPv4-only IP rule (`IpRuleDialog.tsx:25-31`), no API identifier field, no wildcard-scope rule, no `sid` (PARITY rows 18, 23, 28, 51).

### 4.4 Routing
- One flat `<Routes>` of 100+ routes in `App.tsx:94-186`, tab hubs (`UserManagementPage defaultTab=…`) mapped by duplicate routes. A route-object table (data router) gives per-layout `errorElement` and typed params.
- `Suspense` and `ErrorBoundary` are outside `PrivateLayout` (`App.tsx:91-92,102`).

### 4.5 Permissions gating
- The account carries `permissions[]` (`services/api/auth/types.ts:41`, stored at `store/auth/extra-reducers.ts:24`), and nothing reads it: no nav item, button or route checks a permission (`grep hasPermission|permissions.includes` → 0). Every admin sees every menu and learns from a 403 toast. The Tenants menu shows in regular tenants (`components/sidebar/constants.tsx:117-123`) and in feature search (`data/features.json:189-193`), although tenant listing is root-IT only (MTN-004).
- Owner/member rules are not mirrored (PARITY rows 32-33).

### 4.6 Tenant listing and switching (owner rule, UIX-099)
Places that list or switch tenants outside the tenant pages, all to be removed or gated:
1. `components/navigation/TenantSwitcher.tsx` (whole file), mounted at `components/navigation/AppTopNav.tsx:12,75`. It calls `useTenantsList({ limit: 100 })` (`:43`) in every tenant's console and "switches" through `logoutAndRedirect(tenantConsoleUrl(…))` (`:69`).
2. `components/dialog/CreateTenantDialog.tsx`, only opened from the switcher (`TenantSwitcher.tsx:36`). Tenant creation stays at `/tenants/create`.
3. The Tenants sidebar item and the feature-search entry: show only to root IT holding `tenant:read` (UIX-009).
4. `logoutAndRedirect` (`services/api/auth/index.ts:28-31`) exists only for the switcher; remove with it.
5. Tenant details must gain the console and login URLs (`utils/tenant.ts:43` `tenantConsoleUrl`, and the identity URL helper used by `ClientCredentials`).
6. A regular tenant's settings page shows its own console and login URLs.

### 4.7 Accessibility
- Radix primitives give focus traps and keyboard handling for dialogs, menus and selects.
- Gaps: the splash has no live region (identity's has); only 12 files set `aria-label`; icon-only actions rely on `sr-only` in some places (`pages/settings/components/MemberItem.tsx:31`) but not consistently; in the step-up dialog the code input is labelled (`StepUpDialog.tsx:178`) but the "Verification method" label is not tied to its control (`:136`, no `htmlFor`), and a failed verify is reported by toast, not an inline `aria-describedby` message; disabled-without-reason controls (e.g. root tenant name) give no explanation to screen readers; colour-only status in some badges. A WCAG 2.2 AA pass (focus visible, target size 24×24, contrast in both themes) has not been done.

### 4.8 i18n readiness
- No i18n library; every string is inline English. Dates go through three paths: `date-fns` `format` directly (32 files), `lib/formatDate.ts` (27 files), `lib/datetime.ts` (2 files), plus `toLocale*` (20 files). Error messages are assembled by string concatenation (`hooks/useToast.ts`, `services/api/client.ts:256-258`).
- Minimum standard: one `t()` seam (even if only English ships), ICU plurals, one date/number formatter that uses `Intl` with the tenant or browser locale.

### 4.9 Tests
- 150 test files, Vitest + Testing Library, co-located. `test/utils.tsx` wraps Query + MemoryRouter but no Redux store, so components that read the store are tested through `vi.mock` of hooks.
- No MSW, no Playwright/e2e, no coverage thresholds in `vite.config.ts`; Codecov patch 80 % is configured (`codecov.yml`) but not uploaded by CI (TST-022, TST-023).
- Untested: bootstrap/guard state transitions, logout, step-up reuse, OAuth callback error paths, CSRF. `services/api/client.reauth.test.ts` reads the source with `fs.readFileSync` and regexes it (TST-022).

### 4.10 Dead code
- `hooks/useAuth.ts` `checkAuth`, `getProfile`, `updateProfile`, `clearAuthError`; `store/tenant/actions.ts` four of five thunks; `services/api/auth/index.ts` `logoutViaIdentity` (unused today; UIX-001 makes it the logout), `createRegisterProfile`; `API_ENDPOINTS.AUTH.{LOGIN,REGISTER,REGISTER_INVITE,LOGIN_MFA_*,FORGOT_PASSWORD,RESET_PASSWORD}`; `SMSDeliveryPage.tsx:18` `messagebird`; the HYG-006 leftovers (event-route hooks, `useCompleteSetup`, `exportAuthEvents`). No `knip` in lint.

### 4.11 Duplication with `web/identity` and `maintainerd-ui`
- ARC-017: 85 same-path files, 55 diverged (API client, step-up dialog, route guards, inputs, branding, auth store).
- The console depends on neither `@maintainerd/ui` nor a shared runtime package (`package.json`). `components/ui/*` is a separate shadcn copy (25 files).
- Bootstrap, splash, error pages, step-up, OAuth flow, CSRF and the API client should be one shared runtime package plus `@maintainerd/ui` components. That is cross-app work (UIX-210, with UIX-110 and UIX-116 on the identity side); the console tickets here prepare the seams.

Tickets: UIX-009, UIX-014, UIX-015, UIX-016, UIX-017, UIX-018, UIX-019.

---

## 5. Security on the frontend

| Area | Finding | Evidence | Ticket |
|---|---|---|---|
| Credential storage | Good: httpOnly cookies; no refresh credential; marker only in `localStorage`; PKCE verifier in `sessionStorage`; the step-up access credential lives only in the retry closure. | `services/api/oauth/index.ts:145-158`, `services/api/client.ts:229-232` | — |
| Logout | **Broken.** The POST to public `/logout` carries cookies but no `X-CSRF-Token`, so the backend's CSRF gate refuses it (`internal/authn/routes.go:13-24,126`; `internal/platform/middleware/csrf.go:62-90`). The error is swallowed, the cookies stay, and `/login` sends the still-signed-in admin to `/dashboard`. The SSO session is never ended either (`AppTopNav.tsx:149` → `logout()`), and no `id_token_hint` is ever available (`oauth/index.ts:158` reads a body field the server now strips). On a shared machine "Log out" does nothing. | `services/api/auth/index.ts:97-111` | UIX-001 |
| CSRF on management writes | The internal router has no CSRF gate and relies on cookie `SameSite` and the management-audience check (`internal/server/router.go:58-140`). The console sends no CSRF header anywhere. If the backend adds the gate (it exists on the public cookie routes), every console write breaks. Add the double-submit header in the shared client now. | `services/api/client.ts:74-79` | UIX-001 |
| Step-up | Elevated credential discarded after one retry (usability), and cancel or failure produce generic double toasts. Reuse must stay memory-only and expire with `expires_in`. | `services/api/client.ts:225-236` | UIX-002 |
| One-time secrets | Client secret is lost if any later write in the same save fails (including a cancelled step-up). Webhook and client rotation reveal panels are good. The secret stays in the TanStack mutation cache until GC; clear it on reveal-close. | `ClientAddOrUpdateForm.tsx:600-603,652-661`; `pages/webhooks/form/WebhookAddOrUpdateForm.tsx:272-300` | UIX-003 |
| XSS sinks | One `dangerouslySetInnerHTML`: the email preview, DOMPurify-sanitised with the HTML profile, injected into the console's own DOM. `<style>` and inline styles can restyle the console (UI redress). Render it in a sandboxed `iframe srcdoc` instead. React 19 replaces `javascript:` URLs in `href` with a throwing URL, so branding links (`components/layout/LoginLayout.tsx:22-26`) are safe. | `pages/branding/email-templates/details/components/EmailTemplatePreview.tsx:15,29` | UIX-020 |
| Window opening | `window.open(url, "_blank")` without `noopener` for the auth-event export. Same-origin, so low risk; the identity-account link does it right. | `pages/log-monitoring/components/AuthEventListing.tsx:34`, `services/api/auth-events/index.ts:20`; good: `lib/identityAccountUrl.ts:40` | UIX-020 |
| Open redirects | `safeReturnTo` is correct; `ConsoleOAuthRedirect` reloads only a path it built from `location`. The OAuth state mismatch keeps the stored flow (TST-022). | `utils/oauthFlow.ts:12-14,56-62` | UIX-019 |
| OAuth errors | Callback ignores `error`/`error_description`; an attacker-free but confusing path. Show them (escaped) and clear the pending flow. | `pages/auth/OAuthCallbackPage.tsx:27-33` | UIX-005 |
| Config | A production build falls back to `https://auth.maintainerd.local` for the identity origin when nothing is configured; it should fail loudly instead. Dev proxy logs every request (`vite.config.ts` `proxyReq`/`proxyRes`). | `services/api/config.ts:58-64` | UIX-011 |
| Tenant leakage | The switcher lists every tenant in every console (UIX-099). | `components/navigation/TenantSwitcher.tsx:43` | UIX-099 |

---

## 6. Recommended order

1. **UIX-001** logout (security; small).
2. **UIX-002** step-up reuse, then **UIX-003** client save (both block daily use since every write is step-up gated).
3. **UIX-005** tenant-unavailable and OAuth error screens, **UIX-004** error model (they share the error-code table).
4. **UIX-099** (owner) with **UIX-009** permission-aware navigation.
5. **UIX-008** tenant ownership and root rules, **UIX-010** form parity, **UIX-006** signing keys, **UIX-007** role policies (backend list endpoint first).
6. **UIX-011** bootstrap restructure (with identity's UIX-110 and the shared package UIX-210), then **UIX-013** + **UIX-012** states and toasts on top of UIX-208/209, so the shared splash and error states land once.
7. **UIX-019** tests alongside each of the above; **UIX-014…018, 020, 021** as cleanup.
