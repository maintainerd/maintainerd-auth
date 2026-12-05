# ARC-017: Web apps — console and identity are two diverging copies of one frontend platform, with three API-service styles and two data-access styles

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
| 1 | `web/console/src/services/api/{roles,clients,services,tenants,permissions,policies,apis,identity-providers,email-templates,sms-templates,webhooks,ip-restriction-rules,registration-flows,audit-log,auth-events,*-config,…}/index.ts` (about 28 modules) | hand-rolled `success && data` / `throw new Error(response.message …)` | ⬜ Todo |
| 2 | `web/console/src/services/api/{branding,dashboard,event-routes,event-types,invites,workload-identity}/index.ts` | `unwrap` | 🟨 Partial |
| 3 | `web/console/src/services/api/users/index.ts` | `createResourceApi` (target) | ✅ Done |
| 4 | `web/console/src/services/api/{mfa,notifier,oauth-session}.ts` | loose files beside resource folders | ⬜ Todo |
| 5 | `web/identity/src/services/api/{auth,tenants,public-client}/index.ts` | hand-rolled (9 sites) | ⬜ Todo |
| 6 | `web/identity/src/pages/**` — 20 pages import `@/services/api` (e.g. `account/security/ChangeEmailPage.tsx:8`, `login-success/LoginSuccessPage.tsx`, `account-link/AccountLinkPage.tsx`, `oauth/authorize/OAuthAuthorizePage.tsx:7`) | pages call services directly; 5 use `useEffect` fetch | ⬜ Todo |
| 7 | `web/console/src/pages/**` — 4 pages import services, 8 use `useQuery` directly | mostly hooks | 🟨 Partial |
| 8 | 85 same-path files in both apps, 55 diverged (e.g. `services/api/client.ts`, `services/api/config.ts`, `services/api/mfa.ts`, `components/stepup/StepUpDialog.tsx`, `components/auth/RouteGuard.tsx`, `components/inputs/*`, `components/ui/dialog.tsx`, `lib/branding/*`, `store/tenant/actions.ts`, `hooks/useAuth.ts`, `App.tsx`, `main.tsx`) | copy-and-diverge | ⬜ Todo |
| 9 | `web/console/src/components/ui` (25) vs `web/identity/src/components/ui` (9) | separate shadcn copies, not `@maintainerd/ui` | ⬜ Todo |
| 10 | `web/{console,identity}/tsconfig.app.json` | differ (`resolveJsonModule`) | ⬜ Todo |
| 11 | 5 console pages / 1 identity page with raw `<form>` and no react-hook-form | mixed form style | ⬜ Todo |

## How to enforce going forward
- eslint `no-restricted-imports`: `src/pages/**` and `src/components/**` may not import `@/services/api/*` (hooks only). Also forbid the pattern `response.success && response.data` in `services/api/**` (with `no-restricted-syntax`).
- CI script that lists same-path files across `web/console/src` and `web/identity/src` and fails when the count grows. The count should fall to zero as code moves to the shared package.
- A shared `tsconfig.base.json` / eslint config for both apps.

## Related
ECO-007 (console logout route), plan/15 "shared UI library" rules, ARC-015
