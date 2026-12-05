# UIX-015: Dead console code left by the move of self-service and sign-in to the identity app

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (grep: only the definition matches) |
| Mode | Console |
| Component | `web/console/src/hooks/useAuth.ts`, `store/tenant/actions.ts`, `store/auth/actions.ts`, `services/api/{auth/index.ts,config.ts}`, `pages/messaging/sms/SMSDeliveryPage.tsx`, `pages/clients/clientConfig.ts`, `components/dialog/CreateTenantDialog.tsx` |
| Standard | — |
| Found | Frontend audit 2026-12-03 |

## Summary
After interactive sign-in, profile and account management moved to identity, these remain:
- `hooks/useAuth.ts`: `checkAuth`, `getProfile`, `updateProfile`, `clearAuthError` (defined and returned, never called); `fetchProfile` path and `fetchProfileAsync`/`validateAuthAsync` thunks.
- `store/tenant/actions.ts:9-35`: `fetchTenantAsync`, `fetchDefaultTenantAsync`, `fetchTenantByIdentifierAsync`, `initializeTenantAsync` (only `bootstrapTenantAsync` is used at boot).
- `services/api/auth/index.ts`: `createRegisterProfile`; `services/api/config.ts:91-108` `AUTH.{LOGIN,LOGIN_MFA_*,REGISTER,REGISTER_INVITE,FORGOT_PASSWORD,RESET_PASSWORD,REFRESH}` used only by the 401 exemption list.
- `pages/messaging/sms/SMSDeliveryPage.tsx:18` `messagebird` label; `pages/clients/clientConfig.ts:27,73` `login_uri` keys.
- After UIX-099: `components/navigation/TenantSwitcher.tsx`, `components/dialog/CreateTenantDialog.tsx`, `logoutAndRedirect`.
- HYG-006 leftovers still pending an owner decision (event-route CRUD hooks, `useCompleteSetup`, `useAuthEventCount`, `exportAuthEvents`).

## Impact
Readers think the console still signs users in or manages profiles; dead branches survive refactors (UIX-011).

## Recommended fix
Delete the list above (grep each name first, tests included). Add `knip` to `lint` with an allow-list. Keep `logoutViaIdentity` until UIX-001 decides the logout shape.

Preserves: behaviour (deletions only).

## Acceptance criteria
- [ ] `knip` reports no unused exports, or only allow-listed ones.
- [ ] The listed names no longer exist.

## Tests to add
- None beyond the lint step; existing tests keep passing.

## Related
HYG-006, ARC-018, UIX-011, UIX-099, UIX-116 (identity dead code).

## Fix 2026-12-04
- Deleted (each grepped first, tests included): `useAuth` `checkAuth`/`getProfile`/`updateProfile`/`clearAuthError`/`fetchProfile`; thunks `validateAuthAsync`, `fetchProfileAsync`, `fetchTenantAsync`, `fetchDefaultTenantAsync`, `fetchTenantByIdentifierAsync`, `initializeTenantAsync` (and their extra-reducer cases); `useTenant` helpers over them; services `fetchProfile`, auth `createUserProfile`, `createRegisterProfile`, `fetchTenant`, `fetchDefaultTenant`, `fetchTenantByIdentifier`, `fetchTenantList` (UIX-099), `exportAuthEvents` (UIX-020); `TenantSwitcher`, `CreateTenantDialog`, `logoutAndRedirect`, `logoutViaIdentity` (UIX-001/099); `messagebird` label (UIX-010); `API_ENDPOINTS.AUTH.LOGIN_MFA_*`, `REGISTER_INVITE`.
- Kept on purpose: `LOGIN`/`REGISTER`/`FORGOT_PASSWORD`/`RESET_PASSWORD` (they feed the interceptor's no-reauth list), `login_uri` in the known client-config keys (it keeps a legacy key out of the custom-metadata editor), the `setProfile`/`clearError` slice reducers (UIX-011 reshapes the auth slice).
- Left open: `knip` in `lint` (no npm installs allowed in this run), and the HYG-006 event-route hooks / `useCompleteSetup` / `useAuthEventCount`, which still await the owner decision.

## Fix 2026-12-04
`knip` (6.46.1, dev-only, `knip.json` ignores vendored `src/components/ui`) now runs in `npm run lint` and reports nothing. Deleted what it found (each confirmed by tsc after removal): the duplicate `components/form/FormFileUploadField.tsx` and `FormSetupCard`, client-URI CRUD hooks and services (URIs save through the replace-set endpoint since UIX-003), `usePermission`/`useUpdatePermissionStatus` and their services, setup profile schemas, country/timezone/language options, unused validation constants, `serializeCredential`, `authUiTemplateSupportsImage`, `brandingDetailState`, `SAML_METADATA_NAMESPACE`, `isSetupCompleted`, dead types, unused barrel re-exports, and the unused `qrcode` + `@types/qrcode` dependencies (and its leftover entry in the `util-vendor` manual chunk in `vite.config.ts`, which broke the build). Kept and tagged `@public` for the owner decision: the event-route CRUD hooks, `useCompleteSetup`, `useAuthEventCount`. The `LOGIN`/`REGISTER`/… endpoint constants and `login_uri` stay for the reasons in the earlier fix note.

**Tests:** knip in `npm run lint`; existing suites green (`src/lib src/hooks src/services src/components src/pages/setup src/store`, 522 tests, single fork); `tsc -b --noEmit` clean.

**DB:** none
