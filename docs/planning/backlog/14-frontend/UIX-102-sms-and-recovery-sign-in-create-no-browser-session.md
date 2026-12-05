# UIX-102: SMS and recovery-code sign-in create no browser session and return credentials in the response body; magic-link MFA ignores the authenticator code length

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug / Security |
| Severity | High |
| Confidence | Confirmed (traced in code; not run) |
| Mode | Both |
| Component | `web/identity/src/pages/sms-login/SMSLoginPage.tsx`, `web/identity/src/pages/recovery/BackupCodeRecoveryPage.tsx`, `web/identity/src/pages/magic-link/MagicLinkPage.tsx`, `internal/authn/handler_sms_login.go`, `internal/user/handler_account.go` |
| Standard | AUN-008 cookie-mode contract; OWASP ASVS V3.2 (session created by the server, not by script) |
| Found | Frontend audit 2026-12-03 |

## Summary
Two alternative sign-in paths never produce a cookie session:
- **SMS login** (`/sms-login`), which is also the path `LoginForm` and `MagicLinkPage` send users to when the tenant requires a verified phone.
- **Recovery-code login** (`/recovery`), the lockout escape on `AccountLockedPage`.

The SPA omits `X-Token-Delivery: cookie`, and the backend handlers use `resp.Success` instead of `resp.SuccessWithCookies`, so the access, refresh and ID values come back in the JSON body to page script, and no cookie is set. The page then routes as if signed in; the guard sees no session and sends the user to `/login`. Any OAuth flow in progress is lost (`navigate('/')`).

Separately, the magic-link MFA step does not pass the tenant's TOTP length, so 8-digit tenants cannot finish a magic-link login.

## Evidence
- `SMSLoginPage.tsx:56-58`:
  ```ts
  await post(`${API_ENDPOINTS.AUTH.SMS_LOGIN_VERIFY}?${publicAuthQuery()}`, { phone, otp: code })
  showSuccess("Signed in successfully")
  navigate("/", { replace: true })
  ```
  No delivery header, no `refreshAccount()`, no `finishAuthStep`. Redux still says anonymous → `/` → `/login`.
- `internal/authn/handler_sms_login.go:75`: `resp.Success(w, tokens, "Authenticated successfully")`.
- `BackupCodeRecoveryPage.tsx:79-95` posts without the header, then `refreshAccount()` (returns `null`, no cookie) and `navigate("/")`.
- `internal/user/handler_account.go:436`: `resp.Success(w, tokens, "Account recovered successfully")`.
- Cookie delivery exists only in `handler_login.go:198,265,485`, `handler_magic_link.go:218`, `oauth/cookie_delivery.go`, `oauth/handler_callback.go:105` (grep `SuccessWithCookies|SetAuthCookies`).
- AUN-016 copy: `SMSLoginPage.tsx:73-77` "verifying it completes sign-in" is false for an account whose email is not verified; the backend then refuses with a generic message (`service_sms_login.go`, AUN-016 fix).
- `MagicLinkPage.tsx:48-59` builds the MFA challenge without `mfa_totp_digits`; `LoginMFAStep` defaults to 6 (`LoginMFAStep.tsx:41,84`).

## Impact
- Tenants with `require_phone_verification` cannot sign anyone in whose phone is unverified: password and magic link route them to SMS, and SMS cannot create a session.
- A locked-out user with recovery codes cannot get in.
- Long-lived refresh and ID values are exposed to page script on both paths (the AUN-008 class of issue).
- 8-digit TOTP tenants cannot complete magic-link sign-in with an authenticator.

## Root cause
The cookie-delivery switch is opt-in per handler and per call; these two handlers and calls were missed when cookie mode became the identity app's contract.

## Recommended fix
1. Backend: `resp.SuccessWithCookies` in `VerifyOTPPublic` and `VerifyBackupCode`; recovery login keeps going through the login-session path (`4147f775`).
2. SPA: one `signInWith(fn)` helper used by password, MFA, magic link, SMS and recovery: sends `TOKEN_DELIVERY_HEADER`, refreshes the session, then `finishAuthStep({requestId, returnTo})`. Handle `mfa_required` and `require_password_change` from SMS / recovery the same way as password login.
3. SMS page: preserve the flow context (UIX-106); for an email-unverified account explain "verify your email first" and link to it, matching AUN-016.
4. Magic link: pass `mfa_totp_digits` into `LoginMFAStep`.
5. Make the SMS and recovery pages `<form>`s (UIX-112).

## Acceptance criteria
- [ ] SMS login sets the httpOnly session cookies, the response body has no bearer values, and the user lands where a password login would (including back at the relying party with `request_id`).
- [ ] Recovery-code login does the same.
- [ ] `require_phone_verification` tenant: password login → SMS → signed in.
- [ ] Magic link + 8-digit TOTP completes.

## Tests to add
- Backend handler tests: both handlers set cookies and strip bearer values with `X-Token-Delivery: cookie`.
- SPA: `SMSLoginPage` and `BackupCodeRecoveryPage` send the header and call the continuation; `MagicLinkPage` passes the digits.

## Related
AUN-008, AUN-016, `4147f775`, UIX-106, UIX-112.

## Fix 2026-12-03
Root cause: cookie delivery is opt-in per handler and per call; `VerifyOTPPublic` and `VerifyBackupCode` used `resp.Success` and the SPA pages never sent `X-Token-Delivery: cookie`, so tokens went to page script and no session existed. The recovery page also never sent the required `password`, and required a `provider_id` the lockout page cannot know, so recovery could not work from the hosted login at all.

Changes:
- Backend: `internal/authn/handler_sms_login.go` and `internal/user/handler_account.go` use `resp.SuccessWithCookies` (bearer values stripped in cookie mode). `user.LoginResponseDTO` gained the non-serialized tenant cookie-policy fields and `internal/app/adapters_user_sessions.go` copies them, so recovery cookies follow the tenant policy like login. `VerifyBackupCodeDTO.provider_id` is optional; without it the client is resolved by `client_id` (still checked against the provider when given). OpenAPI notes added for both routes.
- SPA: new `hooks/useFinishSignIn.ts` (the shared `finishAuthStep` continuation: detour, `request_id`/`return_to`, or home). `SMSLoginPage` sends the cookie header, handles `mfa_required` with `LoginMFAStep` (tenant digit length), refreshes the account and continues; errors inline (`role="alert"`); it is a `<form>` (Enter submits); "Back to login" keeps the flow query; AUN-016 copy says an unverified email must be verified first. `BackupCodeRecoveryPage` collects the password, sends the cookie header, drops the provider requirement, continues with `useFinishSignIn`, shows errors inline, is a `<form>`. `MagicLinkPage` passes `mfa_totp_digits` to `LoginMFAStep`.

Tests (backend ones fail with the handlers reverted to `resp.Success`):
- Go: `TestSMSLoginHandler_VerifyOTPPublic/cookie_delivery…`, `TestAccountHandler_VerifyBackupCode/cookie_delivery…`, `TestAccountService_VerifyBackupCode_IssuesThroughLoginAndLogsEvent/client_id_alone_resolves_the_client`, `TestVerifyBackupCodeDTO_Validate/provider_id_optional`.
- SPA: `pages/sms-login/SMSLoginPage.test.tsx` (cookie header + continuation with `request_id`, MFA step, inline error); `pages/recovery/BackupCodeRecoveryPage.test.tsx` updated (password + cookie header, no provider + continuation, inline error); `MagicLinkPage.test.tsx` asserts the 8-digit length reaches the MFA step.
