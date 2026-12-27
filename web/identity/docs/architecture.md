# Architecture

How the **hosted sign-in app** of [`maintainerd-auth`](https://github.com/maintainerd/maintainerd-auth) is built. It holds the pages end users see: sign-in, sign-up, password reset, MFA, consent, and their own account. Operators use the [console](../../console/docs/architecture.md) instead.

---

## Overview

A single-page React app with one direction of dependency:

```
Pages / Components
       ↓
   Hooks          (TanStack Query over the services)
       ↓
   Services       (src/services/api: typed calls, one folder per resource)
       ↓
   HTTP client    (axios, src/services/api/client.ts)
       ↓
maintainerd-auth, public API (:8081)
```

Pages never call the HTTP client, hooks never reach into pages, and services know nothing about React.

In the release image the Go server embeds the built app, serves it on port `3001`, and answers `/api` on the same origin. The API address comes from `/config.js` at runtime (`window.__ENV__`), so one image fits every deployment. The app never talks to the management API (`:8080`).

---

## Startup

`src/main.tsx` renders `App`, the composition root (UIX-110):

```
<QueryClientProvider client={queryClient}>
  <RouterProvider router={createBrowserRouter(routes)} />
  <ToastContainer />
</QueryClientProvider>
```

The root layout route in `src/app/routes.tsx` renders the boot gate. It runs two queries in order (`src/app/boot.ts`):

1. **Tenant:** the host, plus `client_id` when the page has one, tells the backend which tenant and theme to use.
2. **Session:** who is signed in, if anyone.

`resolveBootState` turns both into what is shown: a loader, the page, or "service unavailable". A session that could not be checked counts as unknown, never as signed out. Routes marked `tenantOptional` still open when the tenant lookup fails, because the link or client they were opened with says enough.

Nothing else stores the tenant or the session. `useTenant` and `useAuth` read the two queries, and signing out drops every per-user query but keeps the tenant.

---

## Routes

| Group | Examples |
|---|---|
| Sign in and sign up | `/login`, `/register`, `/register/invite`, `/magic-link`, `/sms-login`, `/recovery` |
| Password and email | `/forgot-password`, `/reset-password`, `/email-verification` |
| OAuth | `/oauth/authorize`, `/oauth/consent/:challengeId`, `/device`, `/ciba`, `/oauth/end_session` |
| Account (signed in) | `/account/profile`, `/account/security`, `/account/mfa`, `/account/sessions`, `/account/devices`, `/account/identities`, `/account/data` |
| States | `/account-locked`, `/too-many-requests`, `/tenant-unavailable`, `/service-unavailable`, `/no-access` |

---

## Signing in

1. An app sends the user to `/oauth/authorize`. With no session, the user goes to `/login` with the request kept in the URL.
2. The login page sends the credentials to the public API. If a second factor is needed, the page shows that step.
3. The backend sets HTTP-only cookies. No token is ever readable by JavaScript, and requests that change something carry a CSRF token.
4. The app goes back to the authorization request, asks for consent when the client needs it, and returns the user to the app.

Sensitive account changes can ask for a fresh second factor first; `components/stepup` handles that for every page.

---

## Theming

The tenant's theme arrives with the tenant query. `src/utils/branding.ts` checks each value and writes it to CSS variables, which the components of `@maintainerd/maintainerd-ui` read. Code both apps share is in `web/platform`.

---

## Errors

Every failed request becomes an `ApiError` with a status, a code and a message for users (`src/services/api/errors.ts`, `errorCopy.ts`). Forms show it on the field it belongs to. A tenant that becomes unavailable, or maintenance mode, moves the user to the matching page.

---

## Copy and Formatting

All user-visible copy is in the message catalog (UIX-117), shared in design with the console (UIX-018):

- `src/i18n/index.ts` sets up i18next with ICU MessageFormat. `src/i18n/locales/en/<area>.json` holds the English catalog, one file per area; keys are `<area>.<screen or component>.<element>` and are type-checked, so a missing key fails `tsc`.
- Components use `useTranslation().t`; code outside React imports `i18n` and calls `i18n.t` when it runs, never at module load. yup messages use `lazyT(key)`, so they are looked up at validation time.
- Counts and durations are ICU plurals (`{count, plural, one {# role} other {# roles}`), never `'s'` concatenation; a sentence is one message with placeholders, never joined fragments.
- `src/lib/format.ts` is the only date and number formatter: `formatDateTime(value, preset)`, `formatRelative(value)`, `formatNumber(value, options)`, all on `Intl` in the active locale.
- `eslint-plugin-i18next` (`no-literal-string`) and `no-restricted-syntax` sinks (toasts, `setError`, yup messages) reject new literals in the linted scope; see `eslint.config.js`.
- The locale is resolved by `src/i18n/locale.ts` in the order OIDC `ui_locales` (Core §3.1.2.1) → the user's `language` setting → the tenant default (`branding.metadata.default_locale`) → the browser, and `useLocaleSync` keeps it and `<html lang>` current. A pushed (PAR) request's `ui_locales` comes back with the `login_required` answer. Tenant copy overrides (`branding.metadata.login_page_content[page].title`) are per locale, `{ "en": "…", "fr": "…" }`, with English as the fallback and a plain string read as English.

## Path Aliases

`@/*` maps to `src/*` in both `tsconfig.json` and `vite.config.ts`. Always import via the alias:

```ts
import { useAuth } from '@/hooks/useAuth'
import { fetchUsers } from '@/services/api/users'
```

Relative imports (`../../services/...`) are reserved for sibling files inside the same feature folder.

---

## Built with

| Layer | Library |
|---|---|
| Framework | React 19, TypeScript |
| Build | Vite 7 |
| Routing | React Router 7 (data router) |
| Server state | TanStack Query 5 |
| HTTP | axios 1 |
| Forms | react-hook-form 7, yup 1 |
| Interface | `@maintainerd/maintainerd-ui` (Radix UI), Tailwind CSS 4 |
| Messages | `i18next`, `react-i18next`, `i18next-icu` |
| Tests | Vitest, Testing Library; Playwright in `web/e2e` |

Next: [Getting started](getting-started.md), [Feature list](feature-list.md).
