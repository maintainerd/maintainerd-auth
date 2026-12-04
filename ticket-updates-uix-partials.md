# UIX partial/open ticket updates

## UIX-114 — Status: ✅ Done

## Fix
The step-up token no longer reaches page script in either app. `POST /mfa/step-up/verify` now answers a caller that signed in with its access cookie and sends `X-Token-Delivery: cookie` the way login and refresh already do: the elevated (acr=2) copy of the caller's token replaces the httpOnly access cookie, and the body carries only `expires_in` / `step_up_expires_in` (`access_token` is now `omitempty`). A bearer caller (an `Authorization` header, or no session cookie) still gets the token in the body, so a third-party token can never overwrite the browser session. Both apps send the header on verify; the step-up bridge resolves with nothing and the axios interceptor simply retries the gated request. The hosted authorize step-up (UIX-103) retries `/oauth/authorize` on the elevated cookie instead of a Bearer header. The console's in-memory token cache and request-interceptor reuse (UIX-002) are deleted: reuse inside the step-up window now happens on the cookie, server-side. Route set unchanged (no golden update); OpenAPI operation `mfaMFAVerifyStepUp` documents the cookie delivery. No gRPC step-up RPC exists, so there is no gRPC contract to align. The elevated cookie uses the default cookie attributes (like the OAuth token-exchange cookie), not a tenant's login cookie policy, and lives for the default access-token TTL.

**Tests:** `internal/mfa` `TestMFAHandler_VerifyStepUp_CookieDelivery` (failed before the fix: body held the token, no cookie set); identity `client.test.ts` "403 step_up_required steps up and retries on the session cookie", `OAuthAuthorizePage.test.tsx` "retries once on the elevated session cookie"; console `client.stepup.test.ts`, `stepUp.test.ts` rewritten for cookie reuse. `go test ./internal/mfa`, `./internal/server` (OpenAPI + route table) pass.

## UIX-004 — Status: ✅ Done

## Fix
Item 4, the only part left: validation `details` from a rejected save now land on the offending fields through one helper, `components/form/serverErrors.ts` (`applyServerErrors(parsed, setError, fieldMap, hints)` plus `hintsFromFieldMap`). It is the console's existing mapping (structured details through a backend→form key map, else the first keyword hint, most specific first, with optional replacement copy) lifted out of the 20 forms that each carried a copy; every form now calls it, keeping its own map and hint order. Toasts no longer print raw backend keys: `useToast.showError` labels field errors for a person (`describeFieldErrors`: "Display name cannot be blank"). Sharing the table with identity still waits for the shared runtime package (UIX-210).

**Tests:** `components/form/serverErrors.test.ts`, `hooks/useToast.test.ts` (new); the existing form tests (clients, apis, services, policies, tenants, password policies, registration config) pass unchanged.

## UIX-104 — Status: ✅ Done

## Fix
Field-level placement of validation `details` is in: identity has the same one helper as the console (`components/form/serverErrors.ts`, one copy per app, no third). `useToast.parseError` reads errors structurally, and the auth thunks' rejection now carries `responseData`, so details survive the store. Register, invite registration, profile step, forgot password, reset password, forced password change, change password/email/username and the account profile form put details on their fields and keep the banner/toast only for what no field owns. A field the register form does not render never receives an error (it would vanish). The "phone in use" copy on `VerifyPhonePage` is unchanged (still open from the earlier pass).

**Tests:** `RegisterForm.test.tsx` "puts validation details and a policy refusal on the offending fields"; `components/form/serverErrors.test.ts`; account security page tests updated to the real `parseError`.

## UIX-113 — Status: 🟨 Partial (reset form still has no account identifier for the hidden username input)

## Fix
A server-only password refusal (strength, context words, history, breach) now shows its sentence next to the password field on register, invite registration, reset, forced change and change password, through the shared `applyServerErrors` with a `password` hint and the `new_password` key. Left: the emailed-reset form cannot fill a hidden `autocomplete="username"` input, because the reset link and API carry no account identifier; that needs the backend to expose one for a valid reset token.

**Tests:** `RegisterForm.test.tsx` (policy refusal lands on the password field).

## UIX-105 — Status: ✅ Done

## Fix
The hint-less "Sign out?" confirmation names the relying party: when `client_id` is present the page reads the client's public name from the existing public discovery endpoint `GET /client?client_id=` (display name, else name) through a new `fetchClientName` and says "{App} asked to sign you out of your account." Without a `client_id`, or if the lookup fails, it keeps the generic copy. No backend change: the endpoint already existed on the data plane.

**Tests:** `OAuthEndSessionPage.test.tsx` "asks first without a hint…" (asserts the named copy), "keeps the generic copy when the client cannot be named".

## UIX-109 — Status: 🟨 Partial (audience name not in the consent DTO; DCR `logo_uri`/`policy_uri`/`tos_uri` still not stored)

## Fix
No new columns were needed: a client already carries its own branding (`clients.branding_id` → `branding.logo_url`, `privacy_policy_url`, `terms_of_service_url`) and a `domain`. `GET /oauth/consent/{challenge_id}` now adds `client_logo_url`, `client_uri` (the domain as an https URL), `policy_uri` and `tos_uri` (RFC 7591 names, omitted when empty). Only the client's own branding is used (`ClientBrandingResolver.ResolveByID`, exported from the former private lookup); the tenant/system fallback is never presented as the application's identity. The consent screen shows the logo above the client name and Website / Privacy policy / Terms of service links under the permissions, https-only, opened with `noopener noreferrer`; existing layout kept. OpenAPI schema `OAuthConsentChallengeResponse` documents the fields (and now names `client_id` correctly; it said `client_uuid`). No gRPC consent RPC exists. Left: the target API (audience) name, and persisting the RFC 7591 `logo_uri`/`policy_uri`/`tos_uri` that DCR accepts but drops (that would need client columns; a DCR client today shows only what an admin assigns through branding).

**Tests:** Go `TestOAuthAuthorizeService_GetConsentChallenge` "client identity from its own branding", "no branding of its own shows none" (no fallback query); SPA `OAuthConsentPage.test.tsx` "shows the client's logo, website, privacy and terms links" (a `javascript:` link is not rendered). `go test ./internal/oauth`, `./internal/branding` pass.

## UIX-021 — Status: ✅ Done

## Fix
The three parts left open are in. **DCR filter:** `GET /clients?registered_via=console|dcr` (validated, passed through handler → service → repository `clients.registered_via = ?`); the gRPC `ListClientsRequest` takes the same `registered_via` and the gRPC `Client` now returns `registered_via` (it was REST-only). The console clients list has a "Registration: self-registered / operator" filter (`clientListQuery` maps the labels). **RFC 7592 card:** a self-registered client's overview shows a read-only "Registration metadata" card (registered via, registered at, OAuth client_id, configuration endpoint `…/oauth/register/{client_id}`). **Deleted users:** `GET /users?deleted=true` lists only soft-deleted users (repository uses `Unscoped()` plus `deleted_at IS NOT NULL`), each row with `deleted_at`; gRPC `ListUsersRequest.deleted` and `User.deleted_at` mirror it. Same route and `user:read` guard; the route table is unchanged. The console users list has a "Show: deleted" filter; a deleted row shows a "Deleted" status, does not open the (404) details page, and offers only "Request Erasure" (type-to-confirm, step-up through the shared interceptor) on the existing erasure endpoint. OpenAPI documents both query params. Protos regenerated with the local buf/protoc-gen-go; only `client.pb.go` and `user.pb.go` were kept (the other regenerated files differed only by generator version and were reverted).

**Tests:** Go `TestClientHandler_Get_RegisteredViaFilter` (pass-through, 400 on an unknown value), `TestUserHandler_GetUsers_Deleted`, `TestUserRepository_FindPaginated` "deleted users only" (no soft-delete scope); console `hooks/useClients.test.ts`, `ClientInformation.test.tsx` (card only for DCR), `UserActions.test.tsx` "offers only erasure for a deleted user". `go test ./internal/user`, `./internal/client`, `./internal/app`, `./internal/server` (OpenAPI + route table) pass.

## UIX-017 — Status: 🟨 Partial (axe page tests and jsx-a11y lint need new npm dev dependencies, not added in this run; WCAG 2.2 AA review open)

## Fix
Form error summaries: new `components/form/FormErrorSummary.tsx` (the design-system `Alert`, destructive variant, so `role="alert"`) sits above the actions of all 21 react-hook-form forms that map server errors. After a rejected submit, client-side or server-side, it says how many fields need attention; each message stays on its field, which already carries `aria-invalid`/`aria-describedby`. `applyServerErrors` now focuses the first field it marks, so a keyboard user lands on what to fix. A disabled control says why: the root tenant's name field describes that the name is fixed (its description is the control's `aria-describedby`). Left: `vitest-axe` and `eslint-plugin-jsx-a11y` (new dev dependencies, out of scope: "no new npm dependencies"), and the contrast/target-size review (UIX-201/203).

**Tests:** `components/form/FormErrorSummary.test.tsx`; `serverErrors.test.ts` asserts the focus; the 38 form test files pass with the summary in place.

## UIX-112 — Status: 🟨 Partial (axe gate and jsx-a11y lint still need dev dependencies)

## Fix
Colour-only status sweep done across identity (and the console's chips): every status chip and status icon is paired with text (MFA method "Active/Inactive" chip, protected/not protected panel with distinct icons and a heading, verified-phone and active-factor cards with titles, password checklist with "(met)/(not met)"); no colour-only signal remained to change. Left: the `vitest-axe` gate and `jsx-a11y` lint, which need new npm dev dependencies.

**Tests:** none new (no code change needed for the sweep).

## UIX-016 — Status: 🟨 Partial (the two god-form splits are not done)

## Fix
One shared server-field-error helper per app: `components/form/serverErrors.ts` (`applyServerErrors` + `hintsFromFieldMap`) in the console replaces the copied block in 20 forms (UIX-004), and the identity copy replaces identity's own `pages/account/security/serverErrors.ts` (deleted; its "already in use/taken" matching is now two hints with replacement copy). No form keeps its own field-error loop. Left: splitting `ClientAddOrUpdateForm` (≈1.3k lines, many `useState`) and `BrandingForm` (≈3.4k lines) into react-hook-form sections; that refactor was not started in this pass to keep the diff reviewable and the risk to the client save flow (UIX-003) low.

**Tests:** `components/form/serverErrors.test.ts` (both apps); existing form tests unchanged and passing.

## UIX-115 — Status: 🟨 Partial (immediate `DELETE /account` decision, erasure re-auth that returns, erasure timing from configuration, and `LoginSuccessPage` as a pure continuation page are open)

## Fix
- Privacy consents: "Data & Privacy" has a new "Privacy consents" card (`pages/account/data/ConsentsCard.tsx`) on `GET /account/consents`, showing the newest decision per consent type (given/withdrawn, date, policy version) with "Withdraw" for one still given (`POST /account/consents/withdraw`).
- Sessions: "Sign out other devices" (shown with more than one session) uses `DELETE /account/sessions/others` and keeps this browser signed in, beside the existing "Sign out everywhere".
- Layouts: Connected apps (`/oauth/grants`), the erasure request and phone verification now render in the account shell (`AccountLayout`) instead of the sign-in layout, and "Connected Apps" is in the account nav.
Left: whether the product offers immediate deletion (`DELETE /account`) besides erasure is a product decision; erasure "Sign in again" still logs out to `/login` instead of an in-place re-auth that returns; the "30 days" copy is not read from the retention setting (no public setting found); `LoginSuccessPage` still repeats the account nav.

**Tests:** `ConsentsCard.test.tsx` (newest decision per type; withdraw only a given consent), `AccountSessionsPage.test.tsx` "signs out the other devices without leaving this one".

## UIX-116 — Status: 🟨 Partial (consuming `@maintainerd/ui` for the duplicated primitives is UIX-210; `knip` in CI is UIX-015, skipped)

## Fix
Dead code removed from identity: the console-only `API_ENDPOINTS` keys (`SERVICE` … `DASHBOARD`, none called), `fetchProfile` (no caller) and its `ProfileResponse` type, the tenant list/create/update types (`TenantListParams`, `CreateTenantRequest`, `UpdateTenantRequest`, `TenantListResponse`) and their barrel re-exports, and the `redux-persist` `ignoredActions` for a library that is not installed. `BROKER_HINT_PARAMS` has one definition (`utils/oauthRedirect.ts`, exported) instead of two. Already gone before this pass (verified): the `fetchTenant*` thunks, `useAuth().checkAuth/getProfile/fetchProfile`, `validateAuthAsync`, `fetchProfileAsync` and the legacy `/:tenant/login` regex. Left: replacing the byte-identical/forked primitives with `@maintainerd/ui` (a new dependency, UIX-210) and dead-export checks in CI.

**Tests:** no behaviour change; `tsc -b` clean and the services/store/oauth/utils suites pass.
