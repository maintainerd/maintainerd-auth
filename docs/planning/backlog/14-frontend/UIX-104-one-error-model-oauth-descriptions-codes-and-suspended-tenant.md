# UIX-104: One error model: OAuth `error_description` is dropped, backend sentences are matched as text, and a suspended tenant looks like a server outage

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug / UX |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/services/api/client.ts`, `web/identity/src/hooks/useToast.ts`, `web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx`, `web/identity/src/pages/login/components/LoginForm.tsx`, `web/identity/src/pages/magic-link/MagicLinkPage.tsx`, `web/identity/src/components/auth/AppBootstrap.tsx`, backend `internal/platform/apperror` |
| Standard | RFC 6749 §4.1.2.1 / §5.2; OWASP ASVS V7.4 (generic, non-technical error messages) |
| Found | Frontend audit 2026-12-03 |

## Summary
- The backend's protocol errors are now RFC 6749 shaped (`{error, error_description, request_id}`, OAU-015). The axios interceptor reads only `data.error`, which is now the **code**. The authorize error card prints `invalid_request`, `unauthorized_client`, `step_up_required`; the human sentence ("client_id is not registered for the tenant of this login host") is discarded.
- Flow decisions match backend **sentences**: `'email is not verified'`, `'phone is not verified'` (`LoginForm.tsx:230,241`, `MagicLinkPage.tsx:69`) and the OAuth code through `err.message` (`OAuthAuthorizePage.tsx:113,139`). A copy edit in Go silently breaks sign-in routing.
- 403 `tenant_unavailable` (MTN-003, suspended or inactive tenant) is not handled anywhere: login shows the raw sentence, an existing session becomes "anonymous", and a bootstrap failure becomes "Service Unavailable … unable to connect to our servers" (`AppBootstrap.tsx:117-119`, `ServiceUnavailablePage.tsx`).
- `useToast().showError` concatenates backend field keys into user text (`hooks/useToast.ts:46-56`: "password: must be …").
- Conflicts such as "phone already in use" (`c9aeebf9`) surface as the generic 409 text.

## Evidence
`services/api/client.ts:260-275`:
```ts
const data = error.response.data as { error?: string; details?: string | object; code?: string; request_id?: string }
const errorMessage = data?.error || defaultMessageForStatus(error.response.status)
const apiError = new ApiError({ message: errorMessage, status, code: data?.code, requestId: data?.request_id })
```
`OAuthAuthorizePage.tsx:158,177`: `setError(err.message)` → `<AuthPageHeading subtitle={error} />`.

## Impact
Users of a misconfigured or suspended relying party see machine codes or a false "our servers are down" page; support cannot tell causes apart; any backend message change can break the email/phone verification routing.

## Recommended fix
1. Backend: give the app envelope a stable `code` on every auth error the SPA branches on (`email_not_verified`, `phone_not_verified`, `tenant_unavailable`, `phone_in_use`, `password_policy`, …).
2. `ApiError` carries `{status, code, description, retryAfter, requestId, fields}`; the interceptor fills `code` from `data.code ?? data.error` and `description` from `data.error_description ?? data.error`.
3. One `errorCopy(code)` table (i18n-ready, UIX-117) with user wording for every OAuth and app code; unknown codes fall back to a generic sentence plus a "Reference: {request_id}" line for support. Never print a bare code.
4. Pages branch on `err.code`, never on `err.message`.
5. `tenant_unavailable` → a dedicated status page ("Sign-in for {company} is unavailable. Contact your administrator."), from bootstrap, login and `/account`.
6. `showError` renders field errors on the fields (react-hook-form `setError`) instead of joining keys into a toast.

## Acceptance criteria
- [ ] No screen shows a raw OAuth or app error code.
- [ ] `grep -rn "message === '" web/identity/src` finds nothing outside tests.
- [ ] A suspended tenant shows the "unavailable" page on bootstrap, login and with an existing session.

## Tests to add
- Interceptor unit tests for the RFC 6749 body, the app envelope and an empty body.
- `LoginForm` routes on `code`, not text.

## Related
OAU-015, MTN-003, UIX-103, UIX-107, UIX-111, UIX-117.

## Fix 2026-12-03
Root cause: the interceptor read only `data.error`, which is the code in an RFC 6749 body (the description was dropped and the code printed), routing matched backend sentences, and nothing knew `tenant_unavailable`.

Changes:
- Backend: `apperror.UnauthorizedError` and `ConflictError` carry an optional `Code` (`NewUnauthorizedWithCode`, `NewConflictWithCode`); `HandleServiceError` writes it into the envelope (`code`, omitted when empty, so every other error is unchanged). Codes: `email_not_verified`, `phone_not_verified`, `account_locked` (login, `service_login.go`), `phone_in_use` (`user/service_account.go`, `user/service_user.go`). `tenant_unavailable` already existed.
- SPA `services/api/client.ts`: an RFC 6749 body (no `success`) gives `code = error`, message = `error_description` or the user copy; the app envelope gives its sentence and `code`. New `services/api/errorCopy.ts` (one table for every OAuth and app code, i18n-ready) and `services/api/errors.ts` (`errorCode`, `errorMessage`, structural so thunk rejections work too). No screen prints a bare code: the authorize error card shows copy + server explanation + `Reference: <request_id>`.
- Routing on codes: `LoginForm` (`email_not_verified`, `phone_not_verified`), `MagicLinkPage` (`phone_not_verified`), `OAuthAuthorizePage` (`login_required`, `step_up_required`). The login thunks keep `code`, `retryAfter`, `status` in the rejection. `grep "message === '"` finds nothing in src outside tests.
- `tenant_unavailable` (403, any request) → new `/tenant-unavailable` page ("Sign-in is unavailable … Contact your administrator", tenant branding, warning tokens), allowed by the guard with or without a session; a 403 seen during boot (existing session's `/account`) is replayed when the handler registers.
- `useToast().showError` no longer prefixes backend field keys ("password: …").

Left open: field-level placement of validation `details` (react-hook-form `setError`) and the "phone in use" copy on `VerifyPhonePage` (the code is now sent). The public tenant bootstrap does not disclose tenant status by design (`74567794`), so a suspended tenant shows the page at the first sign-in or session call, not at first paint.

Tests: Go `TestHandleServiceError_Code` (fails with the old `Error()` call), `TestEnforceLoginPhoneVerification…` asserts `phone_not_verified`; SPA `services/api/client.test.ts` (RFC 6749 body, no-description body, app envelope, empty body, tenant_unavailable replay), `LoginForm.test.tsx` routes `email_not_verified` by code with different wording, `postAuthRoute.test.ts` tenant-unavailable page.
