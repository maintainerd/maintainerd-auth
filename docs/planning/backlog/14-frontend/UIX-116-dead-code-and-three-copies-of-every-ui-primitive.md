# UIX-116: Dead code, stale console endpoints, and three copies of every UI primitive

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Hygiene / Consistency |
| Severity | Low |
| Confidence | Confirmed (grep and diff) |
| Mode | Both |
| Component | `web/identity/src/services/api/config.ts`, `web/identity/src/services/index.ts`, `web/identity/src/services/api/tenants/index.ts`, `web/identity/src/store/tenant/*`, `web/identity/src/hooks/useAuth.ts`, `web/identity/src/hooks/useTenant.ts`, `web/identity/src/components/{ui,form,brand,stepup}`, `web/console/src/components/*`, `maintainerd-ui/src` |
| Standard | Owner requirements 2 and 4 |
| Found | Frontend audit 2026-12-03 |

## Summary
Dead code (no callers outside their own module and tests):
- `fetchTenant`, `fetchDefaultTenant`, `fetchTenantBySlug` (`services/api/tenants/index.ts:69-105`), their thunks (`store/tenant/actions.ts`), `useTenant().fetchTenant/fetchDefault/fetchBySlug/initializeFromLocation`, `bootstrapToTenantEntity` re-export.
- `useAuth().checkAuth/getProfile/fetchProfile/updateProfile`, `validateAuthAsync`, `fetchProfileAsync`.
- `API_ENDPOINTS` keys for console routes: `SERVICE`, `API`, `PERMISSION`, `POLICY`, `IDENTITY_PROVIDER`, `CLIENT`, `ROLE`, `USER`, `INVITE`, `BRANDING`, `EMAIL_TEMPLATE`, `SMS_TEMPLATE`, `LOGIN_TEMPLATE`, `AUTH_EVENTS`, `WEBHOOK_*`, `EVENT_*`, `DASHBOARD` (`services/api/config.ts:113-138`); stale header comment (`config.ts:1-19`).
- `TenantListParams`, `UpdateTenantRequest`, `TenantListResponse` types; legacy `/:tenant/login` regex (`AppBootstrap.tsx:115`, `postAuthRoute.ts:58`); duplicated `BROKER_HINT_PARAMS` (`OAuthAuthorizePage.tsx:17`).
- `ignoredActions: ['persist/PERSIST', 'persist/REHYDRATE']` (`store/index.ts`) for a redux-persist that is not installed.

Duplication: `components/ui/{button,card,input,label,select}.tsx` and `form/FormInputField.tsx` are byte-identical to the console's; `dialog`, `FormPasswordField`, `ErrorBoundary`, `StepUpDialog`, `BrandLockup`, `AppLoadingScreen` are diverged forks. `@maintainerd/ui` already has `brand-lockup`, `field-shell`, `form-field`, `skeleton` and 29 primitives; neither app depends on it.

## Recommended fix
1. Delete the dead code listed above (keep `GET /tenant/{name}` client only if a page needs it; none does).
2. Consume `@maintainerd/ui` in both apps for primitives, form fields, brand lockup, splash, status page, step-up dialog and error boundary; delete the local copies (coordinate with UIX-208, UIX-209, UIX-210).
3. Add `knip` (or `ts-prune`) to CI to keep dead exports out.

## Acceptance criteria
- [ ] `knip` reports no unused exports in `web/identity`.
- [ ] No file in `web/identity/src/components/ui` duplicates `@maintainerd/ui`.

## Related
HYG-006, `a2bb0279`, UIX-110, UIX-111, UIX-210 (both apps consume maintainerd-ui).

## Fix 2026-12-06
Identity and the console consume `@maintainerd/maintainerd-ui` 0.1.0 (see UIX-210 Fix 2026-12-06). Identity's `components/ui` primitives (button, card, dialog, dropdown-menu, field, input, label, select, separator, skeleton), its `FieldShell`/`fieldControl` scaffold and `lib/utils` are deleted and imported from the package.

- knip runs in `npm run lint`, which CI runs on every PR, and reports nothing in either app.
- Left: `components/ui/app-splash.tsx`, `route-progress.tsx` and `skeleton-patterns.tsx` are the package's files with translated labels; 0.1.0 does not export them. They carry `shortcut:` comments. `BrandLockup`, `StatusMessage`, the step-up dialog and the error boundary have no package counterpart yet and stay app components.

## Fix 2026-12-06
With `@maintainerd/maintainerd-ui` 0.2.0, which exports them with translatable labels, `components/ui/app-splash.tsx`, `route-progress.tsx` and `skeleton-patterns.tsx` are deleted in both apps, so `src/components/ui/` no longer exists in identity or the console. `StatusMessage`, `lib/contrast.ts`, `lib/toaster.ts` and the `details/ListSkeleton` wrapper went too (the second UIX-210 Fix 2026-12-06).

- No file in `web/identity/src/components/ui` duplicates the package: the directory is gone, and ESLint rejects any `@/components/ui/*` import.
- knip runs without its `src/components/ui/**` ignore and reports nothing in either app.
- `BrandLockup`, the step-up dialog and the error boundary remain app components; they have no package counterpart and are not copies of one.
