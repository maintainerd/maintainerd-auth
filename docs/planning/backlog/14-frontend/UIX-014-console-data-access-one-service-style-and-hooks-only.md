# UIX-014: Console data access mixes three service styles, Redux thunks, raw axios and page-level service calls

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Consistency · Maintainability |
| Severity | Low |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/services/api/**`, `hooks/use*.ts`, `store/{auth,tenant}`, 11 page/component files that call services directly |
| Standard | TanStack Query for server state; one HTTP client; services behind hooks (ARC-017 target pattern, TARGET-ARCHITECTURE R28) |
| Found | Frontend audit 2026-12-03 |

## Summary
ARC-017 describes the shape; this is the console's to-do list now:
- Service modules: `createResourceApi` in one (`services/api/users/index.ts:39`), `unwrap` in about six, hand-rolled `if (response.success && response.data)` in about 28.
- Raw axios outside the client: token exchange (`services/api/oauth/index.ts:150`), logout (`services/api/auth/index.ts:103`); `window.open` download for auth-event export (`services/api/auth-events/index.ts:18-20`).
- Loose files beside resource folders: `services/api/{mfa,notifier,oauth-session,stepUp,debug}.ts`.
- Page/component files that call services directly (not type imports): `pages/auth/OAuthCallbackPage.tsx`, `pages/policies/details/hooks/useServicesByPolicy.ts`, `pages/log-monitoring/components/AuthEventListing.tsx`, `pages/registration-flows/details/components/RegistrationFlowLink.tsx`, `pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx`, `pages/webhooks/details/components/WebhookDeliveries.tsx`, `pages/clients/details/components/ClientCredentials.tsx`, `pages/messaging/sms/SMSDeliveryPage.tsx` (and three more).
- Redux holds `auth` and `tenant` via thunks; the boot path also calls `queryClient.clear()` (`hooks/useAuth.ts:33`). Five tenant thunks exist for one used path.
- `pages/settings/components/*` hosts the tenant-members feature used only by `pages/tenants/details`.

## Impact
Two ways to do everything; each backend change (UIX-004's error model, CSRF in UIX-001) must be applied in several clients.

## Recommended fix
1. Move every service to `createResourceApi` + `unwrap`; delete hand-rolled envelope checks (eslint `no-restricted-syntax` on `response.success && response.data` in `services/api/**`).
2. All HTTP through the one client (protocol calls get a `protocolClient` sharing interceptors, CSRF and error parsing).
3. eslint `no-restricted-imports`: `pages/**`, `components/**` may import `@/services/**` types only.
4. Move `pages/settings/components/*` to `features/tenants/members/*` (or `pages/tenants/details/members/*`).
5. Boot state per UIX-011; delete unused thunks (UIX-015).

Preserves: TanStack Query, hook names used by pages, `ApiError`.

## Acceptance criteria
- [ ] No hand-rolled envelope checks remain; lint enforces it.
- [ ] No page imports a service function.
- [ ] One axios instance (plus a protocol variant sharing its interceptors).

## Tests to add
- Lint rules as tests (CI). Existing hook tests keep passing.

## Related
ARC-017, HYG-006, UIX-011, UIX-015, UIX-004.

## Fix 2026-12-04
- Not started (one service style, protocol client, import lint, moving `pages/settings/components`). New services added in this pass (`signing-keys`, `role-policies`) already use `unwrap`.

## Fix 2026-12-04
- One envelope style: the 85 hand-rolled `response.success && response.data` / `if (!response.success) throw` checks in 33 service modules now use `unwrap()` / `assertSuccess()` from `services/api/_lib/unwrap.ts` (errors are `ApiError` with the same message; a falsy-but-present payload is no longer misread as a failure). Enforced by `no-restricted-syntax` on `src/services/api/**` (both forms).
- Pages/components → hooks: new `useEmailConfig`/`useUpdateEmailConfig`/`useSMSConfig`/`useUpdateSMSConfig` (`hooks/useNotifier.ts`), `usePolicyHistoryVersion`, `useWebhookDeliveries`/`useReplayWebhookDelivery`, `useTestIdentityProviderConnection`, `useMfaStatus` (same query keys and options as before). `@typescript-eslint/no-restricted-imports` (allowTypeImports) on `src/pages/**` and `src/components/**`: only service types, `@/services/api/config` and `@/services/api/errors` may be imported.
- Tenant members feature moved from `pages/settings/components/*` to `pages/tenants/details/members/*` (it is shared by tenant details and tenant settings).
- Left open: the sign-in/sign-out/boot/step-up flows (`pages/auth`, `pages/login`, `pages/logout`, `components/auth`, `components/stepup`, `AppTopNav`) are exempt from the import rule and still call `oauth`/`auth`/`mfa`/`stepUp` services directly; the public-plane calls (token exchange, SAML SP metadata) still use raw axios — a shared `protocolClient` is the remaining item; Redux `auth`/`tenant` thunks (UIX-011); moving the remaining services to `createResourceApi`.

**Tests:** lint rules verified to fire (service import from a page, both envelope forms in a service). Existing suites green: `npx vitest run --pool=forks --poolOptions.forks.singleFork src/services src/hooks src/pages/{policies,webhooks,messaging,identity-providers,dashboard,tenants,tenant-settings} src/test/a11y.test.tsx`; one test mock fixed (`registration-flows/index.test.ts` mocked `ApiError` ignored its constructor argument). `tsc -b --noEmit`, `npm run lint` clean.

**DB:** none

## Fix 2026-12-06
- The Redux `auth`/`tenant` thunks are gone (UIX-011, UIX-110). The console's boot runs as two TanStack queries in `app/boot.ts`, and `useAuth`/`useTenant` read them.
- Still open: a shared `protocolClient` for the public-plane calls (token exchange, logout, SAML SP metadata); routing the sign-in, sign-out, boot and step-up flows through hooks instead of service imports; `createResourceApi` beyond users.

**Tests:** see UIX-011.

**DB:** none

## Fix 2026-12-06
- **One protocol client.** `protocolClient` in `services/api/client.ts` is the public-plane axios instance (base `PUBLIC_BASE_URL`, cookies on). It shares the CSRF double-submit interceptor and the error parser (`toApiError`, now one function used by both instances), and has none of the control plane's 401 re-authentication or step-up retry: a 401/403 on a protocol endpoint is the protocol's answer, not a lapsed console session. The token exchange (`services/api/oauth`), `/logout` and the CSRF probe (`services/api/auth`, `ensureCsrfToken`) and the SAML SP metadata (`services/api/identity-providers`) use it; no service imports `axios` any more. `ApiError.serverMessage` records the server's own sentence, so the token exchange keeps its UIX-005 contract (the RFC 6749 `error_description`, else the sign-in copy).
- **Flows through hooks.** `hooks/useConsoleSignIn.ts` (start, silent `prompt=none`, code exchange; options built once from the boot's tenant), `hooks/useSignOut.ts` (sign-out and the "sign-out incomplete" state for `/logout`), `hooks/useStepUp.ts` (the step-up bridge and the challenge/SMS/email OTP/verify mutations, passkey included), `useMfaStatus` takes `enabled`/`staleTime`, and `useReportBootVerdict` in `app/boot.ts`. `LoginPage`, `OAuthCallbackPage`, `LogoutPage`, `ConsoleOAuthRedirect`, `AppBootstrap`, `StepUpProvider`, `StepUpDialog` and `AppTopNav` call them. The exemptions are removed from `eslint.config.js`: every page and component now passes the service-import rule.
- **`createResourceApi` beyond users.** `api`, `services`, `roles` and `webhooks` CRUD now come from the factory (same endpoints, verbs, query building and failure keys; exported function names unchanged). Kept hand-written on purpose: `policies`, `clients`, `identity-providers` and `registration-flows` return a different row type per verb (detail vs list row vs create response, or a post-processing step), which the factory's single `TRow` does not model; `permissions` has no get-by-id; `tenants` deletes with a confirmation body.

**Tests:** `services/api/client.protocol.test.ts` (MSW: public base URL, RFC 6749 body → code/message/serverMessage, per-status fallback, network error, Retry-After, suspended-tenant report, no re-auth on 401, no step-up on 403 `step_up_required`, CSRF header); `services/api/oauth/exchange.test.ts` (form-encoded grant with cookie delivery, description surfaced, sign-in copy without one, network failure); `hooks/useConsoleSignIn.test.tsx` (options from the boot, refuses without a tenant). `logout.test.ts`, `validateAuthentication.test.ts` and `samlMetadata.test.ts` mock the protocol client. Existing hook, page and service suites green.

**DB:** none
