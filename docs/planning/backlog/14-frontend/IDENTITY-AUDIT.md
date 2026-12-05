# Identity app (hosted login) audit

Frontend audit 2026-12-03. App: `maintainerd-auth/web/identity` (React 19, Vite 7, TS 5.9, Tailwind 4, Redux Toolkit + TanStack Query, react-hook-form + yup, axios, react-toastify). 22.5k lines, 38 test files. Read-only: code was read and grepped; nothing was run. Paths below are relative to `web/identity/src/` unless they start with `internal/` (backend).

Companion documents: [PARITY-MATRIX-IDENTITY.md](PARITY-MATRIX-IDENTITY.md) (backend → frontend, 51 rows) and tickets UIX-101…UIX-118.

## Verdict

The app is careful in places that usually go wrong: same-origin cookie sessions with no token storage, CSRF double-submit, safe `return_to` and invite-callback guards, PKCE + `state` on its own broker leg, sanitised tenant CSS, a single pure route-decision function, and long comments that explain why. It is not yet at Auth0 / Keycloak / Cognito hosted-UI standard for three reasons:

1. **Several sign-in paths that the backend just changed are broken end to end**: forced password change (UIX-101), SMS and recovery-code sign-in (UIX-102), `max_age` and `acr_values` at authorize (UIX-103). A relying party that uses any of them strands its users.
2. **Error handling is string-based and lossy**: OAuth `error_description` is thrown away, backend sentences are matched by text, a suspended tenant looks like a server outage, and in-flow errors go to 5-second toasts (UIX-104, UIX-107).
3. **No single shell**: seven loading styles, five error-page variants, three layouts for account pages, and a separate copy of every primitive the console and `@maintainerd/ui` also carry (UIX-110, UIX-111, UIX-116).

## 1. Initialization and bootstrap

### Current map

| Step | Where | What it does |
|---|---|---|
| 1 | `index.html` | Loads `/config.js` (runtime `window.__ENV__`), then `main.tsx`. Title is `m9d-identity` until branding replaces it. |
| 2 | `main.tsx:9-17` | `StrictMode` → Redux `Provider` → `BrowserRouter` → `App`. |
| 3 | `App.tsx:62-145` | `QueryClientProvider` → `StepUpProvider` → `AppBootstrap` → `ErrorBoundary` → `Suspense(AppLoadingScreen)` → flat `Routes` (51 routes, aliases included). `ToastContainer` sits outside `AppBootstrap` (`App.tsx:129-140`). |
| 4 | `components/auth/AppBootstrap.tsx:42-44` | Applies tenant branding to `:root` CSS variables, title and favicon (`utils/branding.ts:370-455`). |
| 5 | `AppBootstrap.tsx:53-68` | After boot, registers the axios 423/429/503 navigation handler (`services/api/client.ts:145-151`). |
| 6 | `AppBootstrap.tsx:70-77` | `useAuth().initializeAuth()` → `queryClient.clear()` → `initializeAuthAsync` → `GET /account` (`services/api/auth/index.ts:261-275`; 401/403 → anonymous, other errors → `status: 'error'`). |
| 7 | `AppBootstrap.tsx:83-101` | On every `location.search` change: remembers `client_id` in sessionStorage (`utils/clientContext.ts`), and if `client_id` changed, `initializeTenantAsync` → `GET /tenant?domain=<host>&client_id=` (`services/api/tenants/index.ts:26-40`), then publishes the slug + surface client to a module-level registry (`store/tenant/actions.ts:57-68`). |
| 8 | `AppBootstrap.tsx:37,104-106` | Splash until `isInitialized && status !== 'unknown' && tenantSettled`. |
| 9 | `AppBootstrap.tsx:108-119` | Tenant failure → `/service-unavailable`, except on auth/OAuth routes and a legacy `/:tenant/login` regex. |
| 10 | `components/auth/RouteGuard.tsx:13-63` | On `/register` waits for `useOAuthConnections` (second splash, `RouteGuard.tsx:27`). `status === 'error'` renders every route as-is. Otherwise `resolveGuardRedirect` (`utils/postAuthRoute.ts:122-240`) decides. |
| 11 | Pages | Many pages re-derive state: `LoginForm` fetches connections itself (`pages/login/components/LoginForm.tsx:133-152`) though `hooks/useOAuthConnections.ts` exists; `AccountLinkPage`, `VerifyPhonePage`, `ChangePasswordPage` keep a second copy of the account in TanStack Query (`['account']`) next to Redux `auth.account`. |

### Judgement

- **Good**: one gate, one splash, a pure decision function with tests, the "unknown is not anonymous" status model (`store/auth/types.ts:3-17`).
- **Two sources of truth for server state.** The account lives in Redux *and* in TanStack Query; tenant bootstrap lives in Redux *and* in a module-level registry (`utils/clientContext.ts`) *and* in sessionStorage. Thunks write `isAuthenticated` from payload shapes they do not model (the forced-password-change bug, UIX-101, is a direct result).
- **The error boundary is inside the gate** (`App.tsx:64-65`): a throw in `AppBootstrap`, `RouteGuard` or branding code is a white screen. A failed lazy chunk after a deploy shows "Something went wrong" with no automatic reload.
- **`status: 'error'` lets every route render** (`RouteGuard.tsx:39-41`), including account pages with no account, which then fire 401s.
- **Side effects in render-path hooks**: `rememberPublicAuthContext` writes sessionStorage from an effect on every query change; the sticky `client_id` is never cleared on logout (`hooks/useAuth.ts:157-167`).
- **Dead bootstrap API**: `useTenant().fetchTenant/fetchDefault/fetchBySlug/initializeFromLocation`, `useAuth().checkAuth/getProfile/fetchProfile/updateProfile` have no callers (UIX-116).
- **Navigation from axios** via a registered callback (`client.ts:145-151`) is workable but invisible to the router and caused UIX-107.

### Proposed structure (one, for both apps)

```
main.tsx
  <AppProviders>                   providers.tsx: QueryClient, Router, Toaster, StepUp, i18n
    <RootErrorBoundary>            outermost; chunk-load errors reload once
      <BootGate>                   useBoot(): 'booting' | 'ready' | 'tenant-unavailable' | 'offline'
                                   runs tenant + session in parallel (TanStack Query:
                                   useTenantBootstrap(host, clientId), useSession())
                                   renders <SplashScreen/> from @maintainerd/ui until ready
        <RouterProvider router={createBrowserRouter(routes)} />
```

- **Routes grouped by layout route**, each with a `handle.access` of `public | anonymous-only | session | protocol | status`:
  - `AuthShell` (LoginLayout): login, register, forgot/reset, magic link, SMS, recovery, verify email.
  - `ProtocolShell`: authorize, callback, consent, device, CIBA, end-session, logout.
  - `AccountShell` (AccountLayout): every `/account/*` page, connected apps (`/oauth/grants`) and erasure.
  - `StatusShell`: not-found, no-access, locked, too-many-requests, unavailable.
- **One guard**: keep `resolveGuardRedirect` pure; feed it `handle.access` instead of path lists.
- **Server state in TanStack Query only** (`['session']`, `['tenant', host, clientId]`). Redux is removed from the identity app: both slices are server state. Align with the console auditor before deciding for both apps.
- **Flow context as one object** (`useAuthFlow()`): `client_id`, `request_id`, `return_to`, `prompt`, `login_hint`, `max_age`, read from the URL, threaded by one `flowLink(path)` helper (UIX-106).
- **Errors as data**: one `ApiError` with `{status, code, description, retryAfter, requestId}`; pages switch on `code` (UIX-104).

## 2. Loading, error, empty states and toasts

### Loading UI inventory

| # | Where | Look |
|---|---|---|
| L1 | `components/layout/AppLoadingScreen.tsx:21-55` | Full-screen brand lockup + `Loader2` + "{message}…", `role="status"`, tenant background. Used by bootstrap (`AppBootstrap.tsx:105`), Suspense (`App.tsx:66`), registration wait (`RouteGuard.tsx:27`), authorize (`OAuthAuthorizePage.tsx:192`), callback (`OAuthCallbackPage.tsx:129`), consent (`OAuthConsentPage.tsx:48`), magic link (`MagicLinkPage.tsx:97`), end-session (`OAuthEndSessionPage.tsx:41`). |
| L2 | `web/console/src/components/layout/AppLoadingScreen.tsx` | The console's copy: `bg-background` instead of the tenant page background, 56 px icon, no `role="status"`, different `BrandLockup` fork. **This is why the two apps' loading screens look like different products.** |
| L3 | `pages/account/mfa/MFAPage.tsx:257-275`, `pages/account/mfa/MfaShell.tsx:59-67`, `pages/register/components/RegisterForm.tsx:138-141` | Hand-rolled `animate-pulse` skeletons, each with its own shapes. |
| L4 | `pages/account/sessions/AccountSessionsPage.tsx:193`, `pages/account/devices/AccountDevicesPage.tsx:149`, `pages/account/profiles/AccountProfilesPage.tsx:211`, `pages/account/identities/LinkedIdentitiesPage.tsx:168`, `pages/account/settings/AccountSettingsPage.tsx:30-35`, `pages/account/phone/VerifyPhonePage.tsx:77-78` | Plain grey "Loading…" / "Loading sessions…" paragraph, no spinner, no `role="status"`. |
| L5 | `pages/register/invite/components/RegisterInviteForm.tsx:164-165`, `pages/oauth/grants/OAuthGrantsPage.tsx:57`, `pages/login/components/LoginForm.tsx:422-427` | Inline `Loader2` + text panel (three sizes). |
| L6 | `components/stepup/StepUpDialog.tsx:131`, `pages/account-link/AccountLinkPage.tsx:122` | Centered text only ("Preparing verification…", "Checking sign-in status…"). |
| L7 | `components/form/FormSubmitButton.tsx:29` and ~20 buttons | Button spinner or label swap ("Signing in...", "Verifying…"): mixed `...` and `…`. |
| L8 | `pages/login-success/LoginSuccessPage.tsx:65-131` | No loading state at all: "You're signed in" and the account grid flash while the OAuth continuation resolves and redirects. |

### Error and status pages

| Page | Icon chip | Title style | Button | Branding passed | Keeps OAuth flow |
|---|---|---|---|---|---|
| `NotFoundPage.tsx` | `size-14`, `bg-muted` | `text-2xl font-semibold`, sentence case | primary "Back to sign in" | yes | no |
| `NoAccessPage.tsx` | `size-14`, raw `bg-amber-100` | semibold, sentence case | primary | yes | no |
| `ServiceUnavailablePage.tsx` | `size-14`, `bg-destructive/10` | semibold, Title Case | primary "Try again" | yes | n/a |
| `TooManyRequestsPage.tsx` | `size-16`, raw `bg-red-50` | `font-bold`, Title Case | outline "Back to Login" | **no** | no |
| `AccountLockedPage.tsx` | `size-16`, raw `bg-amber-50` | `font-bold`, Title Case | outline "Back to Login" | **no** | no |
| `ErrorBoundary.tsx:39-56` | none | semibold | primary "Reload page" | no shell at all | — |
| Authorize / callback error (`OAuthAuthorizePage.tsx:165-188`, `OAuthCallbackPage.tsx:103-125`) | `size-14` destructive | branded copy + raw server code | primary | yes | no |
| Consent error (`OAuthConsentPage.tsx:54-65`) | `size-14` | semibold | outline "Back" → `/login` | yes | no |
| Account-link invalid, Erasure, VerifyPhone (`AccountLinkPage.tsx:59-76`, `ErasurePage.tsx`) | `h-12 w-12` bare icon | `text-xl`/`text-2xl font-bold` | outline `<a href>` (full reload) | no | no |

52 places use raw palette classes (`text-emerald-600`, `bg-red-50`, `bg-amber-50`, `text-green-600`) instead of status tokens, so they ignore tenant theming, dark mode and the contrast work in UIX-202 and UIX-204.

### Toasts

- One `ToastContainer` (`App.tsx:129-140`): bottom-right, 5 s auto-close, `theme="light"` hard-coded (no dark mode).
- About 90 `showError`/`showSuccess` calls. Toasts carry errors that belong in the flow: MFA code wrong (`LoginMFAStep.tsx:58-79`), step-up failures, consent submit, device/CIBA decisions, SMS send/verify. A screen-reader or keyboard user may miss a 5-second toast (WCAG 2.2.1).
- `useToast().showError` concatenates backend field keys into the message (`hooks/useToast.ts:46-56`, "password: …").
- Some flows show the same error twice (inline + toast): `AccountLinkPage.tsx:52-56`, `VerifyEmailPage.tsx:86-89`.

### Target (UIX-111, with UIX-208 and UIX-209)

From `@maintainerd/ui`: `SplashScreen` (L1/L2 merged), `Skeleton` (already in `maintainerd-ui/src/components/ui/skeleton.tsx`), `InlineSpinner`, `StatusPage` (icon, title, body, primary + secondary action, `tone`: info/warning/danger/success via tokens), `InlineAlert` (`role="alert"`), `EmptyState`. Rule: in-flow errors are inline alerts; toasts only for background confirmations ("Session revoked").

## 3. Consistency and code quality

| Area | Finding | Ticket |
|---|---|---|
| Structure | Pages are well split, but `services/api/config.ts:113-138` still lists 20 console endpoints (`/roles`, `/webhook-endpoints`, `/dashboard`…); stale header comment (`config.ts:1-19`: "GET /client?client_id=…, then GET /tenant/{derivedIdentifier}"). | UIX-116 |
| Components | `components/ui/*` are byte-identical copies of the console's (`button`, `card`, `input`, `label`, `select`, `FormInputField`); `StepUpDialog`, `ErrorBoundary`, `FormPasswordField`, `BrandLockup` are diverged forks. `@maintainerd/ui` (brand lockup, field shell, form field, skeleton) is used by neither app. | UIX-116 |
| Data fetching | Three patterns: Redux thunks (auth), TanStack Query (account pages), `useEffect` + `useState` (`LoginForm.tsx:133-152`, `OAuthConsentPage.tsx:21-33`, `OAuthAuthorizePage.tsx`). `fetchAccount` swallows every error into `null` (`services/api/auth/index.ts:277-283`). | UIX-111 |
| Forms | Login/register/reset/profile use react-hook-form + yup. MFA step, step-up, SMS login, consent, device, CIBA, recovery use loose `useState` and are not `<form>`s, so Enter does not submit (`LoginMFAStep.tsx:181`, `StepUpDialog.tsx:248-255`, `SMSLoginPage.tsx:92-127`). | UIX-112 |
| Password rules | `components/form/passwordRules.ts` mirrors length/classes and the symbol regex exactly (same as `internal/platform/security/security.go:192`). Gaps: fallback min 12 vs backend fallback 8 + all classes (`password_policy.go:41-53`); `min_strength_score` (default 2) and the "must not contain your email/username" rule are not shown, so users meet raw backend text such as "password strength score 1 is below the required minimum of 2". | UIX-113 |
| Routing | 51 flat routes, 6 of them aliases; legacy `/:tenant/login` regex (`AppBootstrap.tsx:115`, `postAuthRoute.ts:58`) has no route. `BROKER_HINT_PARAMS` duplicated (`OAuthAuthorizePage.tsx:17`, `utils/oauthRedirect.ts:4`). | UIX-110, UIX-116 |
| Error model | Backend sentences matched as strings: `'email is not verified'`, `'phone is not verified'` (`LoginForm.tsx:230,241`, `MagicLinkPage.tsx:69`), `'login_required'` via `err.message` (`OAuthAuthorizePage.tsx:113,139`). | UIX-104 |
| Accessibility | Landmarks and field wiring are good (`FieldShell` `aria-describedby`, `role="alert"` errors, `<main>`). Gaps: no focus move or title change on route change; password visibility toggle `tabIndex={-1}` (`components/form/FormPasswordField.tsx:87`); step-up method cards lack `aria-pressed` (`StepUpDialog.tsx:197-210`, while `LoginMFAStep.tsx:118` has it); non-form flows; toasts for flow errors; colour-only status chips; no `eslint-plugin-jsx-a11y`, no axe tests. | UIX-112 |
| i18n | No i18n layer; ~all strings inline; `useLoginPageCopy` covers a handful of tenant-editable screens; `ui_locales` ignored; dates via bare `toLocaleString()`. | UIX-117 |
| Tests | 38 files, good on utils and account pages. **No tests** for `OAuthAuthorizePage`, `OAuthEndSessionPage`, consent, device, CIBA, `SMSLoginPage`, `LoginSuccessPage`, `AccountLinkPage`, `ErasurePage`, the axios interceptor, or the reducers with real `RouteGuard` (the AUN-022 test stops at the thunk payload, `store/auth/loginPasswordChange.test.ts`). | UIX-118 |
| Dead code | `fetchTenant`, `fetchDefaultTenant`, `fetchTenantBySlug` + thunks + hook wrappers; four unused `useAuth` functions; `services/index.ts` re-exports; `TenantListParams`/`UpdateTenantRequest` types. | UIX-116 |

## 4. Security

| Topic | Finding | Severity | Ticket |
|---|---|---|---|
| Session handling | Cookie sessions, `X-Token-Delivery: cookie`, nothing in localStorage. **Exceptions**: SMS login and recovery-code login get tokens in the JSON body and no cookie (`SMSLoginPage.tsx:56`, `BackupCodeRecoveryPage.tsx:79`; backend `handler_sms_login.go:75`, `handler_account.go:436`). Step-up returns an acr=2 access token to page JS (`StepUpDialog.tsx:127`, `client.ts:210-213`). | High (SMS/recovery), Low (step-up) | UIX-102, UIX-114 |
| Open redirects | `return_to` is same-origin + interaction-route allow-listed (`utils/oauthRedirect.ts:79-89`); account-link and authorize-continuation guards are narrower; invite callback https-only, no userinfo (`oauthRedirect.ts:198-209`); all cross-origin navigations use backend-returned, backend-validated URLs (`redirect_uri` from authorize/consent/continue, `redirect_url` from broker resume, `authorization_url` from link start). `post_logout_redirect_uri` is validated server-side. No open redirect found. | — | — |
| XSS sinks | No `dangerouslySetInnerHTML`, `innerHTML`, `eval`. Tenant CSS values filtered (`utils/branding.ts:184-207`, no `url(`, `;`, `{}`); template images through `safeAuthTemplateImageUrl`. | — | — |
| Content spoofing | `/login?error_description=…` renders any attacker text inside the tenant's branded card (`LoginForm.tsx:392-399`); `OAuthCallbackPage.tsx:187` the same; CIBA `binding_message` comes from the URL (`OAuthCIBAPage.tsx:16`), defeating its purpose. | Medium | UIX-108, UIX-114 |
| Device / CIBA phishing | Approve buttons with no server-provided client name, scopes or binding message (RFC 8628 §5.4). | Medium | UIX-108 |
| Framing | Identity SPA: `frame-ancestors 'self' https://<console> https://*.<console>` (`internal/webui/webui.go:86-93,174-180`); API: `frame-ancestors 'none'` + `DENY`. Consent and login are therefore not clickjackable from third-party origins. Dev (Vite) sends no CSP. | — | — |
| URL hygiene | Federated MFA challenge (`mfa_challenge`) stays in the address bar, history and any Referer after use (`LoginForm.tsx:52-57,71`). | Low | UIX-114 |
| Storage | `client_id` persists in sessionStorage across flows and logout (`utils/clientContext.ts:1,41-48`); `register_fullname` is never cleared (`hooks/useAuth.ts:157-167`). | Low | UIX-114 |
| Account existence | Forgot-password, magic link and SMS send answer alike. Login reveals "email is not verified" / "phone is not verified" only after the password check (`internal/authn/service_login.go:206-238`). Registration returns "already registered" (backend decision). The lockout page wording is per-identifier, not per-account. | — | — |
| Autofill | Login `username` + `current-password`, register/reset `new-password`, codes `one-time-code`. Missing: a hidden `username` field on reset and forced-change forms so password managers save the new password against the right account. | Low | UIX-113 |

## 5. Tickets

| ID | Severity | Title |
|---|---|---|
| UIX-101 | High | Forced password change never shows: the reducer marks the user signed in and the guard redirects away |
| UIX-102 | High | SMS and recovery-code sign-in create no browser session; magic-link MFA ignores the code length |
| UIX-103 | High | `max_age` loops, `acr_values`/step-up dead-ends and `login_hint` is ignored at authorize |
| UIX-104 | Medium | One error model: OAuth `error_description` dropped, backend sentences matched as text, suspended tenant shown as an outage |
| UIX-105 | Medium | RP-initiated logout ends on raw API JSON or an unbranded server page |
| UIX-106 | Medium | Detours and status pages drop the OAuth flow (`request_id`, `return_to`, `client_id`) |
| UIX-107 | Medium | A 429 or 423 anywhere in sign-in navigates away and discards the step in progress |
| UIX-108 | Medium | Device and CIBA approval show no server-verified request details; CIBA binding message comes from the URL |
| UIX-109 | Medium | Consent screen below hosted-UI standard |
| UIX-110 | Medium | Bootstrap: two sources of server state, error boundary inside the gate, routes not grouped by shell |
| UIX-111 | Medium | Seven loading styles, five error-page variants and toasts for in-flow errors |
| UIX-112 | Medium | Keyboard and screen-reader gaps in the sign-in flows |
| UIX-113 | Medium | Password field rules do not match the enforced policy |
| UIX-114 | Low | URL, storage and in-page credential hygiene |
| UIX-115 | Low | Account area parity: consents, account deletion, other sessions, layouts |
| UIX-116 | Low | Dead code and three copies of every UI primitive |
| UIX-117 | Low | Not i18n-ready |
| UIX-118 | Medium | Protocol pages, reducers and the axios interceptor have no tests; no a11y gate |

### Recommended order

1. **UIX-101, UIX-102, UIX-103** (sign-in correctness; each is small and needs one backend touch).
2. **UIX-104 + UIX-107** (error model; unblocks honest copy everywhere) with **UIX-118** tests written alongside 1-2.
3. **UIX-106, UIX-105, UIX-108, UIX-109** (protocol completeness).
4. **UIX-110 → UIX-111** (bootstrap and shell, coordinated with the console and UIX-208, UIX-209, UIX-210 so both apps take the same `@maintainerd/ui` splash, status page and skeleton).
5. **UIX-112, UIX-113** (accessibility and password UX, on top of the shared components).
6. **UIX-116, UIX-115, UIX-114, UIX-117** (cleanup, account parity, hygiene, i18n).
