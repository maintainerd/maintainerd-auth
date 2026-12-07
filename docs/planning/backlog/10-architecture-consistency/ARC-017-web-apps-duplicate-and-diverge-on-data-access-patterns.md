# ARC-017: Web apps — console and identity are two diverging copies of one frontend platform, with three API-service styles and two data-access styles

| Field | Value |
|---|---|
| Status | 🟨 Partial (row 8: 74 same-path files still differ, 43 to converge and 31 app-owned on purpose, held by a shrink-only guard; 5 re-export shims wait for their importers to move; the console's `components.services.*` → `components.api.*` rename waits on a coverage fix) |
| Type | Consistency · Maintainability |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `web/console/src`, `web/identity/src`, `maintainerd-ui` (sibling repo) |

## Summary
Both SPAs are disciplined in the small. They use strict TypeScript with zero `any`, kebab-case folders, PascalCase components, co-located tests, an axios client that normalises errors into `ApiError`, and react-query plus Redux Toolkit for session state. In the large they are inconsistent:
- **85 files exist in both apps under the same path; 55 of them have already diverged.** This includes the API client, the step-up dialog, route guards, form inputs, branding and the auth store.
- The console has three service-module styles. The generic `createResourceApi` factory is used by one module, the `unwrap` helper by about six, and about 28 still hand-roll `if (response.success && response.data) … throw new Error(response.message…)`, even though `unwrap.ts` says it exists to replace that copy-paste.
- Identity pages call `services/api` directly (20 pages) and fetch in `useEffect` (5), while console pages go through `hooks/use*.ts`.

plan/15 says shared UI belongs in `@maintainerd/ui`, but neither app depends on it.

## Evidence
Hand-rolled vs factory in the same app (`web/console/src/services/api/roles/index.ts:23-42` vs `web/console/src/services/api/users/index.ts:39`):
```ts
export async function fetchRoles(params?: RoleQueryParams): Promise<RoleListResponse> {
  const queryParams = new URLSearchParams()
  …
  const response = await get<ApiResponse<RoleListResponse>>(endpoint)
  if (response.success && response.data) {
    return response.data
  }
  throw new Error(response.message || 'Failed to fetch Roles')
}
// users/index.ts
const userApi = createResourceApi<User, CreateUserRequest, UpdateUserRequest, UserListResponse>(
```
Page-level data access in identity (`web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx:1,7,36`, `pages/account/security/ChangeEmailPage.tsx:8`):
```ts
import { useEffect, useRef, useState } from 'react'
import { authorizeOAuth } from '@/services/api/oauth'
  useEffect(() => {
import { initiateEmailChange, verifyEmailChange } from '@/services/api/account'
```
`web/console/src/services/api/client.ts` (362 lines) and `web/identity/src/services/api/client.ts` (371 lines) differ in 378 normalised lines.

## Target pattern
TARGET-ARCHITECTURE R28.
- Services: `createResourceApi` for CRUD, plus `unwrap`/`assertSuccess` for bespoke calls. No hand-rolled envelope checks.
- Pages and components get server state only through `hooks/use<Resource>.ts` (react-query). Redux holds `auth`/`tenant` session only.
- Code that both apps need (API client core, `ApiError`, step-up dialog, inputs, branding contract, `ui/*`) lives in `@maintainerd/ui` (presentational) or a shared workspace package (client/runtime). The apps import it and never copy it.
- References: `web/console/src/hooks/useRoles.ts`, `web/console/src/services/api/_lib/resource.ts`.

## Checklist
| # | File / area | Current style | Status |
|---|---|---|---|
| 1 | `web/console/src/services/api/{roles,clients,services,tenants,permissions,policies,apis,identity-providers,email-templates,sms-templates,webhooks,ip-restriction-rules,registration-flows,audit-log,auth-events,*-config,…}/index.ts` (about 28 modules) | hand-rolled `success && data` / `throw new Error(response.message …)` | ✅ Done |
| 2 | `web/console/src/services/api/{branding,dashboard,event-routes,event-types,invites,workload-identity}/index.ts` | `unwrap` | ✅ Done |
| 3 | `web/console/src/services/api/users/index.ts` | `createResourceApi` (target) | ✅ Done |
| 4 | `web/console/src/services/api/{mfa,notifier,oauth-session}.ts` | loose files beside resource folders | ✅ Done |
| 5 | `web/identity/src/services/api/{auth,tenants,public-client}/index.ts` | hand-rolled (9 sites) | ✅ Done |
| 6 | `web/identity/src/pages/**` — 20 pages import `@/services/api` (e.g. `account/security/ChangeEmailPage.tsx:8`, `login-success/LoginSuccessPage.tsx`, `account-link/AccountLinkPage.tsx`, `oauth/authorize/OAuthAuthorizePage.tsx:7`) | pages call services directly; 5 use `useEffect` fetch | ✅ Done |
| 7 | `web/console/src/pages/**` — 4 pages import services, 8 use `useQuery` directly | mostly hooks | ✅ Done |
| 8 | 85 same-path files in both apps, 55 diverged (e.g. `services/api/client.ts`, `services/api/config.ts`, `services/api/mfa.ts`, `components/stepup/StepUpDialog.tsx`, `components/auth/RouteGuard.tsx`, `components/inputs/*`, `components/ui/dialog.tsx`, `lib/branding/*`, `store/tenant/actions.ts`, `hooks/useAuth.ts`, `App.tsx`, `main.tsx`) | copy-and-diverge | 🟨 Partial |
| 9 | `web/console/src/components/ui` (25) vs `web/identity/src/components/ui` (9) | separate shadcn copies, not `@maintainerd/ui` | ✅ Done |
| 10 | `web/{console,identity}/tsconfig.app.json` | differ (`resolveJsonModule`) | ✅ Done |
| 11 | 5 console pages / 1 identity page with raw `<form>` and no react-hook-form | mixed form style | ✅ Done |

## How to enforce going forward
- eslint `no-restricted-imports`: `src/pages/**` and `src/components/**` may not import `@/services/api/*` (hooks only). Also forbid the pattern `response.success && response.data` in `services/api/**` (with `no-restricted-syntax`).
- CI script that lists same-path files across `web/console/src` and `web/identity/src` and fails when the count grows. The count should fall to zero as code moves to the shared package.
- A shared `tsconfig.base.json` / eslint config for both apps.

## Related
ECO-007 (console logout route), plan/15 "shared UI library" rules, ARC-015

## Fix 2026-12-06

**Target.** It is the console's pattern, which is already TanStack Query's documented one and matches TARGET-ARCHITECTURE R28. Both apps now follow it:
- **HTTP/API client.** One axios client per app. Every envelope goes through `services/api/_lib/unwrap.ts` (`unwrap` / `assertSuccess`), and CRUD resources use `createResourceApi`. A page never calls `get`/`post` itself.
- **Data access.** Pages and components reach the server only through `src/hooks/use<Resource>.ts`. Reads are `useQuery` with a query-key factory; writes are `useMutation`. A page's own `pages/**/hooks/` folder counts as the hook layer for that page.
- **Shared code.** It goes to `@maintainerd/maintainerd-ui` when it is presentational, and to a shared workspace package when it is client/runtime code. That package is not built yet (row 8 below).

Each rule is enforced by lint in both apps, so no new copy of the old styles can come back. The rules:
- `no-restricted-syntax` bans `x.success && x.data` and any `!x.success` in `services/api/**`. In the console, this second selector replaces the narrower `IfStatement` one, which missed `!res.success || !res.data`.
- `@typescript-eslint/no-restricted-imports` covers `src/pages/**` and `src/components/**`. Only `import type` and the helper modules are allowed: `config` and `errors` in both apps, plus `rateLimit` in identity. The regex now also catches the bare `@/services` barrel, which the console's two setup forms used to get around the rule.

**Unwrap semantics (both apps).** The server's text is used only for a failed envelope: `message` first, then a string `error`. A success envelope without data now throws the catalog copy, not the server's success sentence ("… fetched successfully"). Identity's `unwrap` now also takes a full catalog key, as the console's already did. Tests: `services/api/_lib/unwrap.test.ts` in both apps; identity's is new.

**Rows.**
- **1–3.** The console's last hand-rolled site, `fetchTenantBootstrap`, now uses `unwrap` (`services/api/tenants/index.test.ts` is new). The rest of the console was already converted, apart from the soft reads in row 5.
- **5.** Identity's `auth` (magic link, WebAuthn login, registration context, account reads) and `tenants` now use `unwrap`/`assertSuccess`, with the same catalog copy. These calls now throw `ApiError` with status 0 where they used to throw a plain `Error`.
  - `validateAuthentication`/`fetchAccount` (both apps) and `fetchAuthEventCount` (console) are deliberate soft reads: an envelope without data is null/0, not an error. They keep a `success ? data : null` read, which the lint rules allow.
- **6.** All 40 identity pages and components that imported a service value now use hooks. New hooks, each with a test file:
  - `useAccount`, `useLinkedIdentities`, `useMfa`, `useStepUp` (the same shape as the console's `useStepUpBridge`), `useOAuth`, `useLogin`, `useEmailVerification`.
  - `useInviteContext`, `usePasswordReset` and `useAccountLink` are covered through their pages' tests.

  How behaviour was kept the same:
  - Reads that used to be `useEffect` fetches use `retry: false`, `staleTime: 0` and `gcTime: 0`, so they still fetch once per mount and do not retry.
  - Calls with side effects on mount (authorize, code exchange, magic-link verify) stay mutations fired from the same once-guarded effect.
  - Literal query keys that other code reads (`['account','settings']`, `['client-name', id]`, `['account-link', token]`) are unchanged.
  - Raw client calls in pages now live in service functions:
    - account: `fetchLinkedIdentities`, `startIdentityLink`, `completeIdentityLink`, `unlinkIdentity`, `sendPhoneVerification`, `verifyPhone`;
    - mfa: `recoverWithBackupCode`;
    - auth: `verifyEmail`, `sendEmailVerification`, `sendSMSLoginCode`, `verifySMSLogin`.
  - The limit-redirect registration moved from `AppBootstrap` to `routeLimitRedirects()` in `app/boot.ts`.
  - `ApiError` is re-exported from `services/api/errors`, so pages can branch on it without importing the client.
- **7.** The console's two setup forms imported the setup-token accessors through the `@/services` barrel. They now take them from `hooks/useSetup`. The page-local hooks (`pages/*/details/hooks/`) are the hook layer and stay where they are.
- **9.** Already closed by UIX-210 (PR #98): neither app has `src/components/ui` any more, and both consume `@maintainerd/maintainerd-ui` 0.2.0.
- **10.** `web/identity/tsconfig.app.json` sets `resolveJsonModule` explicitly. The two `tsconfig.app.json` files are now identical.

**Coverage.**
- Identity rose from 70.8 / 78.2 / 61.8 / 70.8 to 73.0 / 80.4 / 70.0 / 73.0 (statements / branches / functions / lines). Its floor in `vite.config.ts` was raised to 72 / 80 / 69 / 72. The console is unchanged at 63.1 / 81.7 / 63.3 / 63.1.
- Changed-line coverage, measured on `lcov.info` against `origin/main`, is 91.4% for identity and 90.0% for the console.

**Left open.**
- **Row 4.** Move the console's `services/api/{mfa,notifier,oauth-session}.ts` into resource folders. It is a mechanical rename across about 12 importers, kept out to hold this PR's size down.
- **Row 8: the shared platform package.** 94 same-path files exist today; 8 are identical and 86 have diverged. A `web/shared` workspace package cannot land from `web/**` alone, because the root `Dockerfile` builds each app from its own directory (`COPY web/console/ ./`, `COPY web/identity/ ./`), and CI caches per app. The next step changes the Dockerfile build context and the CI `cache-dependency-path`, and then moves the client/runtime code into the package:
  - `services/api/client.ts` core (`ApiError`, CSRF double-submit, refresh, step-up retry);
  - `services/api/{errors,stepUp,debug,types}.ts`, `_lib/{unwrap,query,resource}.ts`;
  - `utils/oauthFlow.ts` (PKCE), `lib/{webauthn,format,userAgent,mfaMethods}.ts`, `lib/queryClient.ts`;
  - `i18n/index.ts` setup, `test/{setup,pseudo,axe}.ts`.

  After that, a CI check should fail when the same-path count grows.
- **Design-system candidates, for a later `@maintainerd/maintainerd-ui` release (not moved here).** These are presentational and duplicated in both apps:
  - `components/form/{FormInputField,FormPasswordField,FormSelectField,FormSubmitButton}`, `components/inputs/{FormEmailField,FormPhoneField,FormUrlField,FormPasswordFieldWithPolicy}`;
  - `components/card/SettingsCard`, `components/details/ListingItemCard`, `components/brand/BrandLockup`, `components/icon/MaintainedAuthIcon`;
  - `components/layout/AppLoadingScreen`, `components/ErrorBoundary`;
  - the step-up dialog's view (`components/stepup/StepUpDialog`);
  - the status pages' layout (`pages/{not-found,service-unavailable,tenant-unavailable,no-access}`).
- **Row 11.** Raw `<form>` without react-hook-form is not touched.

## Fix 2026-12-06

This second pass covers rows 4, 8 and 11. The target set by the first pass stays the same: one `unwrap`/`assertSuccess` envelope contract, TanStack Query hooks as the only data-access path, and shared code in a package. This pass adds two things:
- **Forms.** A form where the user types into fields uses react-hook-form (`useForm` + `register`, with `applyServerErrors` for a rejected submit), as react-hook-form's docs recommend.
- **Same-path files.** Until the package exists, a file at the same path in both apps is either an identical copy or a listed, shrinking exception.

**Row 4: resource folders.** Every service is now a folder, the same in both apps:
- console: `services/api/mfa.ts` → `mfa/index.ts`, `notifier.ts` → `notifier/index.ts`, `oauth-session.ts` → `oauth/session.ts`;
- identity: `services/api/mfa.ts` → `mfa/index.ts`.

The `@/services/api/mfa` and `@/services/api/notifier` imports still resolve, so only relative imports changed (`client.ts`, `auth/index.ts`, `oauth/index.ts` and two tests). New test: console `services/api/notifier/index.test.ts`.

**Row 8: one platform, guarded copies (first part).**
- **One envelope helper.** `services/api/_lib/unwrap.ts` is now the same file in both apps. It is the console's version: a full catalog key, plus optional interpolation values. Identity's bare `failedTo` action names are gone:
  - 59 call sites in `services/api/{account,auth,mfa,oauth}/index.ts` now pass `components.api.failedTo.<action>`, so the copy shown is unchanged;
  - `services/api/failureCopy.test.ts` (identity, new) checks that each of the 59 calls throws its own catalog sentence.
- **Other files made identical:**
  - `lib/userAgent.ts`: the console's catalog key `components.userAgent.unknown` was renamed to `unknownDevice`; the text is the same. New shared test: `lib/userAgent.test.ts`.
  - `components/form/FormSelectField.tsx`: identity gains the `footer` slot. Identity's `components.selectField.placeholder` became `components.form.selectOption`, with the same text.
  - `components/form/serverErrors.{ts,test.ts}`, `test/axe.ts` and `i18n/i18next.d.ts`, whose differences were only comments.
- **Guard.** `src/test/platformDrift.test.ts` is an identical file in both apps that `npm run test:cov` runs in CI. It lists every same-path file under `src/` as either `SHARED` (must stay byte-identical) or `DIVERGED`:
  - a `DIVERGED` entry that converges or disappears fails, so a fix also deletes it;
  - `DIVERGED_MAX` (82) may only go down;
  - an unlisted same-path file fails.

  Today there are 99 same-path files: 17 shared and 82 diverged. The first pass counted 94 with 8 identical.
- **Not done: the workspace package itself.** The root `Dockerfile` builds each SPA from its own directory (`COPY web/console/ ./`), and CI's `cache-dependency-path` is per app. A `web/platform` package therefore needs changes to `Dockerfile` and `.github/workflows/ci.yml`, which this pass could not touch. When they can change:
  1. Add `web/package.json` workspaces and a `web/platform` package.
  2. Move the `SHARED` files into it, then the runtime list from the first pass (`client.ts` core, `errors`, `stepUp`, `debug`, `types`, `_lib/{query,resource}`, `utils/oauthFlow`, `lib/{webauthn,format,mfaMethods,queryClient}`, `i18n/index.ts`, `test/{setup,pseudo}`).
  3. Point the Dockerfile at `web/` as its build context.

  The guard turns into a check that the package has no copies left. Converging the remaining 82 files means real decisions: catalog keys (`components.passkey.*` vs `components.webauthn.*`, `components.services.*` vs `components.api.*`), the console-only `StepUpCancelledError`, and different retry and toast policies in `lib/queryClient.ts`.
- **Design-system candidates.** The list in the first pass is unchanged. Add `components/form/FormSelectField`, which is now identical in both apps.

**Row 11: forms.**
- `pages/recovery/BackupCodeRecoveryPage.tsx` (identity) was the last multi-field form held in `useState`. It now uses `useForm`.
  - Behaviour is kept: the email is checked on submit, and its error clears on the next keystroke (`reValidateMode: 'onSubmit'` + `clearErrors`). Submit stays disabled until there is a password and a code, and `isSubmitting` replaces the hand-kept `loading`.
  - New test: "clears the email error on the next keystroke, not on revalidation".
- Deliberately not converted, because there is no field to register or validate:
  - the console's five checkbox pickers: `AssignUserRolesDialog`, `AssignClientRolesDialog`, `AssignUsersToRoleDialog`, `AddRolePermissionsDialog` and `PolicyAssignDialog`. They hold a selection set, and their `<form>` exists only for the submit button.
  - identity's single-code steps (`LoginMFAStep`, `SMSLoginPage`, `OAuthDevicePage`, `StepUpDialog`). Each holds one code that the server validates.

  `SecurityFormPage` is the scaffold whose three callers already use `useForm`.

**Coverage.**
- Console: 63.1 / 81.7 / 63.3 / 63.1 → 63.2 / 81.9 / 63.5 / 63.2 (statements / branches / functions / lines); its floor went from 62 / 81 / 63 / 62 to 63 / 81 / 63 / 63.
- Identity: 73.0 / 80.4 / 70.0 / 73.0 → 75.1 / 81.1 / 76.9 / 75.1; its floor went from 72 / 80 / 69 / 72 to 74 / 81 / 76 / 74.
- Changed-line coverage against `origin/main`, measured on `lcov.info`, is 100% in both apps (console 24/24 lines, identity 103/103).

**Left open.** Row 8's workspace package and the 82 diverged files, as above.

## Fix 2026-12-06

This third pass builds row 8's workspace package, the step the second pass could not take because it needed the root `Dockerfile` and CI. The target stays the one #109 and #115 chose; this pass adds where shared code lives: **client/runtime code both apps need is in one npm workspace package and the apps import it; nothing is copied.**

**Layout.**
- `web/package.json` is an npm workspace root (`platform`, `console`, `identity`) with one `web/package-lock.json`. The two per-app lockfiles are gone. Console's resolved versions are kept exactly; identity's `jsdom` moves from ^25 to ^30 to match the console (vitest loaded the hoisted copy anyway). `web/e2e` stays outside the workspace with its own lockfile.
- `web/platform` is `@maintainerd/auth-platform` (private, version 0.1.0). It ships TypeScript source; each app's Vite and `tsc` compile it, so each app type-checks the package's catalog keys against its own `en` catalog. Exports: `@maintainerd/auth-platform/components/*` (`.tsx`) and `@maintainerd/auth-platform/*` (`.ts`).
  - `api/{ApiError,types,unwrap,stepUp,debug}.ts`;
  - `components/form/{FormInputField,FormSelectField,FormSubmitButton}.tsx`, `form/serverErrors.ts` (with the `ParsedError` type);
  - `lib/{format,userAgent,webauthn}.ts`;
  - `test/{setup,axe,pseudo}.ts` for the apps' tests, and `test/i18n.ts` for the package's own.
- The package never imports app code (`no-restricted-imports` on `@/`). It reads copy through the i18next singleton each app initialises; `installApiDebug(config)` and `switchToPseudoLocale(catalog)` take what used to come from `@/`.
- The package has its own `build` (`tsc -b`), `lint` (eslint + knip), `test:cov` (floor 100 / 94 / 100 / 100, as measured) and `test:a11y` (axe on the shared form controls).

**Build and CI.**
- `Dockerfile`: one `web` stage installs the workspace from `web/package.json` and the lockfile; the `console` and `identity` stages build with `npm run build --workspace <app>`, and the backend copies `/web/<app>/dist`.
- `.github/workflows/ci.yml`: the Frontend matrix is `[console, identity, platform]`, installs once at `web/` with `cache-dependency-path: web/package-lock.json`, and uploads the package's coverage under a `platform` flag. Playwright installs with `npm ci --prefix ..`.
- `web/{console,identity}/Dockerfile.local` now build from the `web/` context (`docker build -f console/Dockerfile.local web`), with a `web/.dockerignore`.
- Each app's `index.css` sources classes from `../../platform/src` and from the hoisted `../../node_modules/@maintainerd/maintainerd-ui/dist`. The built CSS of both apps is byte-identical to `main`'s, and the JS chunk list is unchanged.

**Row 8: what moved and what was decided.**
- All `SHARED` files that are code moved: the three form controls, `serverErrors`, `userAgent`, `unwrap`, `debug`, `test/axe`, `test/pseudo`, `test/setup`. Both apps' copies and their duplicate tests are deleted.
- Six `DIVERGED` entries converged into the package:
  - `services/api/types.ts`: the console's, which adds `PaginatedResponse`.
  - `lib/format.ts` and `lib/format.test.ts`: the console's, which adds the `datetime-local`/RFC3339 helpers identity does not call.
  - `services/api/_lib/unwrap.test.ts`: both suites merged in the package.
  - `services/api/stepUp.ts`: one catalog key family, **`components.api.*`** (identity's, and the folder the code lives in). The console's `components.services.stepUpUnavailable` became `components.api.stepUpUnavailable`, with the same text.
  - `lib/webauthn.ts`: **`components.webauthn.*`**, after the module. The console's `components.passkey.cancelled` became `components.webauthn.cancelled`, with the same text. Identity's `serializeCredential` comes along; the console does not call it.
- `ApiError` is one class in `api/ApiError.ts`, holding both apps' optional fields (`serverMessage` for the console, `requestId` and `uiLocales` for identity). Each client imports it and re-exports it, so `instanceof` holds across the apps' code and the package.
- `StepUpCancelledError` stays console-only, in `services/api/errors.ts`: only the console's client turns a closed dialog into a silent `STEP_UP_CANCELLED`. Identity's step-up callers handle the rejection themselves.
- **`lib/queryClient.ts` is kept apart on purpose.** One shared policy would change what users see:
  - the console toasts every failed query that is not `meta.silent`, while identity's 23 queries render their own error states, so a shared toast would add new toasts on the hosted login;
  - the console retries mutations once on 5xx/network, which identity must not do (a retried OTP or backup-code verify burns an attempt).

  The standard to converge on later is TanStack Query's: queries retry with a predicate that skips definitive 4xx, mutations never retry, and a toast only for failed background refetches. That needs a product call on the console's mutation retry.
- Five app paths stay as one-line re-exports, so their importers need no change in this PR: `lib/format.ts` (77 importers), `services/api/_lib/unwrap.ts` (42), `services/api/types.ts` (71), `lib/webauthn.ts` and `services/api/stepUp.ts` (10 each, including `vi.mock` paths).

**Guard.** `src/test/platformDrift.test.ts` is identical in both apps and now checks:
- `SHIMS`: each holds nothing but comments and `export … from '@maintainerd/auth-platform/…'`;
- `SHARED`: only the four files that cannot move (`main.tsx`, `i18n/i18next.d.ts`, and the two guards), byte-identical;
- `DIVERGED`: 76 files, `DIVERGED_MAX = 76` (was 82), shrink-only as before;
- new: no app file may be a byte copy of a package file.

**Coverage.**
- Each app's coverage still counts the package code that app runs, as it did when the code was a copy (`allowExternal`, absolute include globs); Codecov's per-app flags ignore those paths, and the `platform` flag covers them.
- Console: 63.2 / 81.8 / 63.5 / 63.2 → 63.1 / 81.5 / 63.4 / 63.1, above its unchanged 63 / 81 / 63 / 63 floor.
- Identity: 75.1 / 81.1 / 76.9 / 75.1 → 75.0 / 81.3 / 76.3 / 75.0, above its unchanged 74 / 81 / 76 / 74 floor. New tests: `services/api/rateLimit.test.ts`, and three `useToast` copy-source cases.
- Platform: 100 / 95.0 / 100 / 100.
- Changed-line coverage, measured on the three `lcov.info` files against `origin/main`: 99.6% (247/248).

**Left open.**
- The 76 `DIVERGED` files. Next, in order:
  1. rename the console's `components.services.failed.*` to `components.api.failedTo.*` (44 files, one mechanical pass);
  2. `lib/mfaMethods.ts` (identity's `{label, codeLabel}` catalog shape);
  3. `services/api/{errors,config,client}.ts`: the client core (CSRF, refresh, step-up retry) behind an app-supplied config;
  4. `utils/oauthFlow.ts` (a shared PKCE core with per-app flow fields);
  5. `lib/queryClient.ts`, after the product call above.
- Point the five shims' importers at the package, then delete the shims.
- `codecov.yml` has no `platform` flag entry yet, so the package's coverage gets only the default gates. The root `README.md` and `docs/contributing/*` still describe per-app `npm ci`. Both are outside this pass's files.
- The maintainerd-dev compose must build `Dockerfile.local` with `web/` as the context.
- The design-system candidates listed in the first pass are unchanged.

## Fix 2026-12-06

This fourth pass continues row 8 inside the `web/platform` workspace that #119 built. `Dockerfile` and `.github/workflows/ci.yml` already install the workspace and run the package's checks, so neither changes here. The target is unchanged: client/runtime code both apps need lives in `@maintainerd/auth-platform`, each catalog uses one key family for shared copy, and a same-path file is either converged, listed as still to converge, or listed as app-owned with its reason.

**Moved to the package.**
- `lib/mfaMethods.ts` → `web/platform/src/lib/mfaMethods.ts`. Identity's shape is kept: each factor has a `label` and a `codeLabel`, under `components.mfaMethods.<factor>.{label,codeLabel}`. The console's flat keys (`components.mfaMethods.totp`, …) became `components.mfaMethods.totp.label`, …, with the same text; it also gains the `codeLabel` strings, copied from identity's catalog, so the package's keys type-check in both apps. The console's step-up dialog still shows its own code label, so nothing it renders changes.
- Importers now use `@maintainerd/auth-platform/lib/mfaMethods`: the console's `components/stepup/StepUpDialog.tsx` and `hooks/useStepUp.ts`; identity's `components/stepup/StepUpDialog.tsx`, `hooks/useStepUp.ts`, `hooks/useLogin.ts` and `pages/login/components/LoginMFAStep.tsx`. No shim was added.
- The package declares `lucide-react` (^1.28.0, the version both apps use) as a peer and dev dependency.
- New test: `web/platform/src/lib/mfaMethods.test.ts` (labels, code labels, the webauthn and numeric flags, and `extractMFACode`). `src/test/i18n.ts` gains the `mfaMethods` copy.

**Made identical.** `components/stepup/StepUpProvider.tsx` differed only in comments and JSX layout. It is now the same file in both apps. It imports each app's own dialog and bridge, so it cannot move to the package and is listed as `SHARED`.

**Decisions on the remaining differences.**
- **`StepUpCancelledError` stays console-only.** Identity does not need it: its step-up callers handle the rejection themselves. Converging `hooks/useStepUp.ts` would mean identity rejects with the console's class, so the file stays `DIVERGED`.
- **`lib/queryClient.ts` stays apart on purpose**, for the reasons the third pass gave: a shared toast policy would add toasts to the hosted login, and a shared mutation retry would burn OTP attempts. It is now listed as app-owned.
- **The console's `components.services.*` → `components.api.*` rename is not in this PR.** It was done and tested, then taken out. The rename covered 196 keys in 42 files; `failed.*` became `failedTo.*`, and `signInIncomplete`, `replayInitiated`, `unknownError` and `stepUpUnavailable` moved under `api`. Most of those call sites are console service functions that no unit test loads, so changed-line coverage was 27%. A test that drives every service through a failed envelope (in the style of identity's `failureCopy.test.ts`) raises it, but loading those modules adds about 170 uncovered branches that v8 attributes to line 1 of each module (import-binding artefacts, with or without `vi.mock`). The console's branch coverage then falls from 81.5% to 80.6%, below its 81% floor. The next pass should either:
  1. add that test together with real tests for about 30 uncovered branches elsewhere; or
  2. switch the console to `coverage.experimentalAstAwareRemapping` as a deliberate measurement change, re-baseline its floors upward, and then land the rename.

**Guard.** `src/test/platformDrift.test.ts` is still identical in both apps. The old `DIVERGED` list is now split in two:
- `DIVERGED`: 43 files still to converge;
- `APP_OWNED`: 31 files that share a path but do a different job in each app, grouped by reason:
  - the composition root, routes and boot (`App.tsx`, `app/*`);
  - each app's catalog files and `index.css`;
  - `i18n/index.ts` (identity resolves the language from `ui_locales` and the tenant);
  - barrels and constants (`components/*/index.ts`, `lib/constants/*`, `lib/validations/index.ts`, `services/index.ts`);
  - `lib/queryClient.ts`;
  - `services/api/config.ts` (control plane vs public plane);
  - the test harness and sweeps (`test/{utils,a11y.test,pseudoLocale.test}`);
  - the console's login, logout and login-page preview copy, which only share a name with identity's hosted pages;
  - `utils/postAuthRoute.*`.

Both lists follow the stale-entry rule. `DIVERGED_MAX` (now 74, was 76) caps the two together, so reclassifying a file cannot raise the count. `utils/branding.ts` stays `DIVERGED`, because `resolveBrandingLogoUrl` exists in both apps.

**Coverage.**
- No floor changed.
- Console: 63.1 / 81.5 / 63.2 / 63.1 (statements / branches / functions / lines), above its 63 / 81 / 63 / 63 floor.
- Identity: 75.1 / 81.4 / 76.5 / 75.1, above its 74 / 81 / 76 / 74 floor.
- Platform: 100 / 94.8 / 100 / 100, above its 100 / 94 / 100 / 100 floor.
- Changed-line coverage against `origin/main`, measured on the three `lcov.info` files, is 98.0% (48/49). The one missed line is identity's copy of `StepUpProvider`'s dialog element; the console's identical copy is covered.

**Left open.**
- The 43 `DIVERGED` files. Next, in order:
  1. the `components.services.*` rename above;
  2. `services/api/{errors,client}.ts`: the client core behind an app-supplied config;
  3. `utils/oauthFlow.ts`;
  4. `utils/branding.ts` (`resolveBrandingLogoUrl`);
  5. the presentational candidates for `@maintainerd/maintainerd-ui`.
- Point the five shims' importers at the package, then delete the shims.
- `codecov.yml` has no `platform` flag yet, and the root `README.md` and `docs/contributing/*` still describe per-app installs. Both are outside this lane's files.
