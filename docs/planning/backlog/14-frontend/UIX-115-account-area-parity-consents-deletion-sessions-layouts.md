# UIX-115: Account area parity: consent records, account deletion, "sign out other devices", re-auth return path, and layouts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Parity / UX |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/account/*`, `web/identity/src/pages/account/erasure/ErasurePage.tsx`, `web/identity/src/pages/oauth/grants/OAuthGrantsPage.tsx`, `web/identity/src/pages/login-success/LoginSuccessPage.tsx`, `web/identity/src/components/layout/AccountLayout.tsx`, `internal/user/routes.go` |
| Standard | Keycloak Account Console; GDPR Art. 7(3), 17 |
| Found | Frontend audit 2026-12-03 |

## Summary
Backend endpoints with no or partial UI:
- `GET /account/consents`, `POST /account/consents/withdraw` (`d4aab0a3`, `internal/user/routes.go:129-133`): no client function or page.
- `DELETE /account` (`routes.go:98`, IDP-020): no UI; only the erasure request exists. Decide whether the product offers immediate deletion, erasure, or both, and say which in the copy.
- `DELETE /account/sessions/others` (`routes.go:122`): not used; the sessions page offers per-session and "all".
- Erasure re-auth (`ErasurePage.tsx:79-99`): "Sign in again" logs out to bare `/login`; the user does not come back to finish. Use a re-auth flow that returns (`prompt=login`-style, UIX-103) instead of logout.
- Erasure copy says "within 30 days" (`ErasurePage.tsx:31,73`): not derived from the retention setting.

Layout drift: `ErasurePage`, `VerifyPhonePage` and the connected-apps page `/oauth/grants` render in `LoginLayout`; `/oauth/grants` and erasure are not in the `AccountLayout` nav (`AccountLayout.tsx:15-22`). `LoginSuccessPage.tsx:100-121` repeats the account nav as a card grid and a faint "Delete account" link.

## Recommended fix
1. Add "Privacy & consents" (list + withdraw) and "Connected apps" (grants) to `AccountShell` and the nav.
2. "Sign out other devices" uses `/account/sessions/others`.
3. Danger zone in "Data & Privacy": erasure (and delete, if kept) with in-place re-auth that returns to the page.
4. Erasure timing from configuration.
5. `LoginSuccessPage` becomes a pure continuation/redirect page (UIX-111); the account home is `/account/profile`.

## Acceptance criteria
- [ ] Every self-service `/account/*` backend route has a UI or a recorded decision not to.
- [ ] All account pages use `AccountLayout` and appear in its nav.

## Tests to add
- Page tests for consents, other-sessions revoke, erasure re-auth return.

## Related
IDP-019, IDP-020, UIX-103, UIX-110, UIX-111.

## Fix 2026-12-05
D1 (account self-deletion with a grace period) is built end to end. Left on this ticket: the re-auth that returns to the page (a stale password-less sign-in still logs out to `/login`, UIX-103) and `LoginSuccessPage` as a pure continuation page (UIX-111). The old "within 30 days" erasure page is gone; the copy now comes from the tenant setting.

- **Setting.** `account_deletion_grace_days` in the registration security config (JSONB, so no column): default 14, range 0–30 (0 = erase at once), validated in `RegistrationConfigDTO` (`internal/secpolicy/{defaults_setting,types,validation_setting,registration_policy}.go`). Console form and view: `web/console/src/pages/security/registration/*`, schema `lib/validations/registrationConfigSchema.ts`. `GET /account` reports it as `account_deletion_grace_days`.
- **`DELETE /account`** (`internal/user/service_account_deletion.go`, handler in `handler_account.go`). It goes through the existing erasure pipeline: the request is a `data_erasure_requests` row, and the existing worker (`ProcessPendingErasureRequests`, compare-and-set claim, batch of 10) erases it when due. The current password is checked; a password-less account relies on the route's existing `RequireRecentAuthentication` gate. In one transaction: an erasure request is filed (a conflict if one is already active); the user is set to `inactive` with `deletion_requested_at`/`deletion_scheduled_for`; every session (reason `user_deleted`) and refresh token is revoked; `oauth_consent_grants` are deleted; and a hashed single-use cancel token is stored (`user:account:deletion_cancel`, expires at the erasure). Then the user gets the new `user:account:deletion` email (seeded in `internal/setup/seeder/010_email_template.go`). With grace 0 the request is claimed `in_progress` and the anonymizer runs at once; if that fails, the request reverts to pending for the worker. The anonymizer clears the deletion columns.
- **Cancel.** Public `POST /account/deletion/cancel` (`{token}`) sits in the strict per-IP credential group with forgot/reset password. Every failure is the same 400. It is listed in `signedOutTokenRoutes` in `internal/server/route_authz_table_test.go`, because it is under the `/account` prefix but has no signed-in subject. Admin `POST /users/{user_uuid}/deletion/cancel` needs `user:update` + step-up, checks `assertCanManageUser`, and writes the audit row `user.deletion_cancel`. Both mark the request `cancelled` (CAS on `pending`, tenant-scoped; too late once the worker has claimed it) and re-enable the account.
- **Events (D9).** Auth events `user_deletion_requested`, `user_deletion_cancelled`, `user_erased`; the erasure worker records `user_erased` (`service_data_erasure.go`). `account.delete` audit row in the handler.
- **Schema (create migrations edited in place).** `029` users: `deletion_requested_at`, `deletion_scheduled_for`. `032` user_tokens: `user:account:deletion_cancel` token type. `049` data_erasure_requests: `cancelled` status. The local/dev DB needs the reset.
- **UI.** Identity: `/account/delete` (`pages/account/delete/DeleteAccountPage.tsx`, replaces `ErasurePage`) asks for password re-entry, states the grace period and needs a two-step confirm. After the request it signs out and shows `/account/deletion/scheduled`; the emailed link opens `/account/deletion/cancel` (`pages/account-deletion/*`), which cancels on a click. Both pages render without a session (`utils/postAuthRoute.ts`, `app/boot.ts`). The unused `/me/erasure-request` client was removed. Console: the user detail page shows "Deletion scheduled for <date>" with a Cancel button (`pages/users/details/components/UserDeletionNotice.tsx`).
- **API docs.** `docs/openapi.yaml` (DELETE /account, both cancel routes), `docs/features/{registration-and-invites,security-settings,sessions,branding-and-templates}.md`. Route golden: only the two new routes added.

**Tests:** Unit: `internal/user/service_account_deletion_test.go` covers wrong password, password-less, already scheduled, grace 0, grace-0 failure deferred, cancel valid / unknown-or-expired / reused / too late / blank, admin cancel, and the cancel URL. `handler_account_deletion_test.go` covers the schedule response, the generic cancel error and the admin cancel. `service_data_erasure_test.go` checks that the worker emits the erase event and none on failure. `secpolicy` covers the range validation and policy mapping, `seeder` the template contract. Integration: `TestAccountDeletion_RequestCancelAndErase` runs request → single-use cancel → request → erase, and checks that the worker erases only the due account (restores the hosted-login client afterwards). Vitest: identity `DeleteAccountPage.test.tsx`, `CancelDeletionPage.test.tsx`, guard cases in `postAuthRoute.test.ts`; console `UserDeletionNotice.test.tsx` and grace-field cases in `RegistrationConfigPage.test.tsx`.

**DB:** create migrations 029, 032 and 049 edited in place; reset the local/dev DB.

## Fix 2026-12-05 (lead review)
- **No re-activation while a deletion is pending.** `userService.SetStatus` and `userService.Update` refuse to set a pending-deletion user `active` with 409 "a deletion is scheduled for this account; cancel it first" (`refuseActivationWhileDeletionPending` in `internal/user/service_account_deletion.go`). These two methods are every path that sets a user active: REST `PATCH /users/{uuid}/status` and `PUT /users/{uuid}`, and the gRPC `SetStatus`/`Update`, which call them. There is no bulk path. Email verification only touches active or pending users, never an inactive one. Cancel stays the only way back. The console's status change and edit form already toast the server message; a `UserHeader` test pins it.
- **`POST /me/erasure-request` removed.** It had no caller once the identity app moved to `DELETE /account`, which files the same erasure request. Removed: the route (`DataErasureSelfRoute`), the `RequestSelf` handler, the unused `RequestErasureInput.RequestedByUserID`, its tests, the OpenAPI entry and the golden line. Kept: the admin endpoint `POST /users/{uuid}/erasure-requests`, `RequestErasure` and `ErasureRequestDTO`, which the admin GDPR flow uses.
- **Branding.** The `account-erasure-*` page keys and their defaults are deleted in both apps (`lib/branding/loginPageContent.ts`); nothing in the backend or seeds referenced them. No "within 30 days" text is left. The only remaining "30 days" text is the admin GDPR erasure dialog, which describes that flow's fixed 30-day schedule and has nothing to do with the deletion grace period.
- **Integration test hygiene.** `serveHostedLoginOnAPISite` restores the identity client's domain and redirect URIs in `t.Cleanup`.

**Tests:** `TestUserService_ActivationRefusedWhileDeletionPending` has one case per path (SetStatus, Update) plus a case where a non-active status is still allowed. `UserHeader.test.tsx` checks the 409 toast. The branding test asserts the keys are gone. `TestAccountDeletion_RequestCancelAndErase` passes by name, and `go test -tags integration -count=1 -p 1 ./tests/integration/` passes as a whole (69s). `./internal/user ./internal/server ./tests/arch ./internal/app ./cmd/server` are green. tsc and lint (eslint + knip) are clean in both apps.

## Fix 2026-12-06
- **Re-authentication returns to the page.** When `DELETE /account` answers `reauthentication_required` (a password-less account whose sign-in is older than the step-up window), "Sign in again" signs out and opens `/login?return_to=/account/delete` (`reauthenticateRoute` in `web/identity/src/utils/oauthRedirect.ts`). After the fresh sign-in, `finishAuthStep` (`utils/oauthContinuation.ts`) lands on that page instead of the account home; a pending OAuth `request_id` still wins. The return path survives the SMS and recovery detours (the existing `return_to`) and the federated round trip (`PendingOAuthFlow.returnTo` in `utils/oauthFlow.ts`, read back by `pages/oauth/callback/OAuthCallbackPage.tsx`), which is how a password-less user signs in. Signing out first, rather than `prompt=login` over the live session, is deliberate: the route guard sends a signed-in user away from `/sms-login` and the recovery page, so only a signed-out browser gets a fresh sign-in by every method. `RequireRecentAuthentication` checks `auth_time`, which every fresh sign-in stamps.
- **Route guard agrees.** `resolveGuardRedirect` (`utils/postAuthRoute.ts`) sends a signed-in user on `/login` with an allowlisted `return_to` to that page, not the account home. Without it the guard, reacting to the new session, raced `finishAuthStep` and won (found by the Playwright spec; the unit tests mock the session).
- **Open-redirect guard.** `safeAccountReturnTo` accepts only a path that starts with a single `/` (not `//` or `/\`), resolves to this origin, and is on an allowlist that holds only `/account/delete`; it returns the path alone. Anything else is ignored and the user lands on the account home as before.
- **`LoginSuccessPage` is a pure continuation page.** It already was (UIX-111): it shows only the splash while it resumes the authorize request or goes to `/account/profile`. The leftovers are gone: the `login-success` / `login-success-mfa-nudge` catalog entries in identity (`i18n/locales/en/loginPages.json`) and the two matching editable "Login Success" pages, with their account tile grid, in the console's branding editor (`web/console/src/lib/branding/loginPageContent.ts`).
- Left open: a magic-link sign-in does not carry the return path (it lands on the account home); abandoning the re-auth leaves the user signed out, as before.

**Tests:** Vitest (identity): `oauthRedirect.test.ts` "accepts only allowlisted same-origin account paths as a re-auth return" (rejects `//evil`, `/\evil`, `https://evil`, `javascript:`, `/account/profile`, `..` traversal, an `/authorize` path, empty, null) and "builds the re-auth sign-in URL carrying the return path"; `oauthContinuation.test.ts` "returns a fresh sign-in to the account page that asked for it" and "ignores a re-auth return_to that is not an allowlisted account path"; `DeleteAccountPage.test.tsx` "sends a stale sign-in to sign in again and back to this page"; `LoginForm.test.tsx` "returns to the account page that asked for a fresh sign-in"; `OAuthCallbackPage.test.tsx` "hands the re-auth return path through the provider round trip"; `postAuthRoute.test.ts` "sends a signed-in user on /login to the allowlisted re-auth return path" and "ignores a re-auth return path that is not allowlisted". Playwright: `web/e2e/tests/identity/account.spec.ts` (seeded user `reauth-return`) signs in with a hostile `return_to` (lands on `/account/profile`) and then with `/account/delete` (lands there). All 16 Playwright specs pass locally against the built stack (Postgres 16, Redis 7). The new spec does not trigger `reauthentication_required` itself: the suite seeds no password-less user and no sign-in older than the step-up window.

**DB:** none
