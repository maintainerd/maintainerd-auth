# Parity matrix: backend changes vs the identity app (hosted login)

Frontend audit 2026-12-03. Range: `maintainerd-auth` `17aecdbc..HEAD` (334 commits) and the `## Fix` sections of the tickets in `tickets/01..13`. Paths are relative to `maintainerd-auth/` (backend) and `web/identity/src/` (SPA). Read-only audit: nothing was run (no npm); every row was traced in code.

Legend: ✅ handled end to end · ⚠️ works but incomplete, or the UX is below hosted-UI standard · ❌ broken or missing · N/A no browser surface.

## OAuth / OIDC protocol

| # | Backend change (commit / ticket) | Status | Where (SPA file:line) | What is needed | Ticket |
|---|---|---|---|---|---|
| 1 | Discovery points browsers at `/oauth/authorize` and `/oauth/end_session` on the identity host (`04a91c7f`, OAU-002, ECO-001, TOK-002) | ✅ | `App.tsx:95-96,109-113` routes both, plus `/authorize`, `/oauth/end-session`, `/end-session` (`fa762306`) | — | — |
| 2 | Form-POST RP-initiated logout bridged to GET (`02b7afe2`) | ✅ | backend `internal/webui/webui.go:104-128` | Dev nginx (other repo) still lacks the bridge | — |
| 3 | Wrong-tenant login host → `{redirect_uri: https://{tenant}.identity…/oauth/authorize?…}` (`4460f062`, ECO-002, TOK-016) | ✅ | `pages/oauth/authorize/OAuthAuthorizePage.tsx:124-128` (`window.location.assign`) | `prompt=none` and PAR keep `invalid_request`; the SPA then shows the raw code (row 6) | UIX-104 |
| 4 | Authorization errors after redirect validation go to the client's `redirect_uri` (`c81be1ae`, OAU-013) | ✅ | `OAuthAuthorizePage.tsx:124-128` | — | — |
| 5 | `prompt=none` silent check (OAU-013; identity framable by console hosts) | ✅ | `OAuthAuthorizePage.tsx:48-63` posts to the parent; backend `webui.go:86-93` | — | — |
| 6 | RFC 6749 error shape `{error, error_description}` on protocol endpoints (`04a91c7f`, `4dfb1fba`, OAU-015) | ❌ | `services/api/client.ts:260-275` reads only `data.error` (the code); `error_description` is dropped; `OAuthAuthorizePage.tsx:158,177` prints it | Parse `error_description`; map OAuth codes to user copy; never print a bare code | UIX-104 |
| 7 | `prompt=login` / `select_account` (`87047472`, `e545ee86`, OAU-014) | ✅ | `utils/postAuthRoute.ts:61-66,197` lets `/login` render over a session | — | — |
| 8 | `prompt=consent` forces the consent screen (OAU-014) | ✅ | backend; SPA consent page | Consent screen quality (row 22) | UIX-109 |
| 9 | `max_age` → `login_required` for a stale session (`service_authorize.go:507-514`) | ❌ | `postAuthRoute.ts:61-66` ignores `max_age`; authenticated `/login` → `/login-success` → resumes `/oauth/authorize` → `login_required` again. **Redirect loop.** | Backend: answer with a `request_id` (`askForLoginAndResume`) for every interactive `login_required`; SPA: show the login form whenever authorize asked for login, even over a session | UIX-103 |
| 10 | `acr_values` / tenant `RequiredACR=2` → `step_up_required` (`da5bcfe3`, `d2b1c90b`, OAU-037) | ❌ | `OAuthAuthorizePage.tsx:136-159` treats it as a fatal error and shows "step_up_required" | Run the MFA/step-up ceremony and re-run authorize. Backend bug: `service_authorize.go:325` measures freshness from `iat`, not `auth_time` (AUN-021 regression) | UIX-103 |
| 11 | `login_hint` | ❌ | not read anywhere (grep) | Prefill the identifier | UIX-103 |
| 12 | `ui_locales` | ❌ | not read | i18n | UIX-117 |
| 13 | PAR request survives login (`47d6159c`, `ca5315f5`, OAU-010) | ✅ | `request_id` threading, `utils/oauthContinuation.ts:63-108` | — | — |
| 14 | Authorize bound to session tenant + trusted host (`da1fc8c6`, MTN-017) | ⚠️ | refusal shown as a raw code (row 6) | Friendly copy | UIX-104 |
| 15 | Consent approval single-use; re-checks the client (`d6a8b21e`) | ⚠️ | `pages/oauth/consent/OAuthConsentPage.tsx:40-42` error only in a 5 s toast | Inline error with a way back to the app | UIX-109 |
| 16 | Consent-requiring client gets only granted permissions (`23c11e90`, OAU-027) | ⚠️ | `OAuthConsentPage.tsx:75-80` lists raw scope strings | Scope descriptions, client identity | UIX-109 |
| 17 | Device / CIBA approve only while pending (`ad88dc65`) | ⚠️ | `pages/oauth/device/OAuthDevicePage.tsx`, `pages/oauth/ciba/OAuthCIBAPage.tsx` errors in toasts | Inline errors; show what is being approved | UIX-108 |
| 18 | CIBA `binding_message` | ⚠️ (security) | `OAuthCIBAPage.tsx:16` reads it from the URL, not from the server's record | Server-provided request details | UIX-108 |
| 19 | Front-channel logout (`ffd81b79`) | ⚠️ | backend `internal/oauth/handler_session.go:107-135` unbranded server page | Brand it or bounce through the SPA `/logout` | UIX-105 |
| 20 | `end_session` takes the client from the hint; `post_logout_redirect_uri` validated (`c2b2da50`, OAU-007) | ⚠️ | `OAuthEndSessionPage.tsx:19` navigates the browser to the JSON API; with no redirect URI or on error the user sees raw JSON (`handler_session.go:58,77`) | Land on `/logout` (or an error page) instead | UIX-105 |
| 21 | Expired but authentic `id_token_hint`; hint-less logout asks first (`443dcf94`, OAU-007) | ✅ | `OAuthEndSessionPage.tsx:13-36` | — | — |

## Authentication, MFA, sessions

| # | Backend change | Status | Where | What is needed | Ticket |
|---|---|---|---|---|---|
| 22 | Forced password change returns a signed ticket, no session; deferred until after MFA (`d9d109df`, AUN-022) | ❌ | `store/auth/extra-reducers.ts:44-53,64-68` mark the user **authenticated with a null account**; `postAuthRoute.ts:163,193-198` then redirects `/login` → `/register/profile`, unmounting `LoginPasswordChangeStep` before it renders. After a change the user re-enters password **and MFA again** (`LoginForm.tsx:323-327`) | Keep the user anonymous on these payloads; resume without a second MFA | UIX-101 |
| 23 | MFA after social / SAML login: `/login?mfa_challenge=…&return_to=…` (`95333c23`, OAU-006, IDP-017, `9102e0d6`) | ✅ | `pages/login/components/LoginForm.tsx:52-57,71`; guard `postAuthRoute.ts:63` | The challenge stays in the address bar and history | UIX-114 |
| 24 | `acr_values` honoured on the broker leg (`d2b1c90b`) | ✅ | backend; SPA follows `return_to` | — | — |
| 25 | SMS login with a verified phone (or an email-verified account) only (`a61dfae0`, AUN-016) | ⚠️ | `LoginForm.tsx:241-245` and `pages/sms-login/SMSLoginPage.tsx:73-77` promise "verifying it completes sign-in", false for an email-unverified account (backend answers a generic refusal) | Accurate copy, route email-unverified users to email verification first | UIX-102 |
| 26 | SMS login session (cookie-mode, AUN-008) | ❌ | `SMSLoginPage.tsx:56-58`: no `X-Token-Delivery: cookie`, no account refresh, `navigate('/')` → guard sends the user back to `/login`. Backend `internal/authn/handler_sms_login.go:75` uses `resp.Success` (no cookies, tokens in the body) | Cookie delivery end to end; shared post-auth continuation | UIX-102 |
| 27 | Recovery-code login uses the login-session path (`4147f775`) | ❌ | `pages/recovery/BackupCodeRecoveryPage.tsx:79-95` no cookie header; backend `internal/user/handler_account.go:436` `resp.Success` → tokens in body, no cookie, `refreshAccount()` returns null | Same as row 26 | UIX-102 |
| 28 | Magic link MFA step | ⚠️ | `pages/magic-link/MagicLinkPage.tsx:48-59` does not pass `mfa_totp_digits` → 8-digit tenants cannot finish | Pass the digits | UIX-102 |
| 29 | Pending registration gets no session (`fd68bc05`, AUN-007) | ⚠️ | `pages/register/components/RegisterForm.tsx:87-90` ✅ routes to verification; `pages/register/verify-email/VerifyEmailPage.tsx:108` then "Sign in" goes to bare `/login`, dropping `request_id`/`return_to`/`client_id` | Thread the flow context | UIX-106 |
| 30 | Account-link confirmation bound to the browser (`5cdb919e`, IDP-003) | ✅ | `pages/account-link/AccountLinkPage.tsx:25-34` reads the identity from `GET /account-link/{id}` | Error shown twice (inline + toast), off-pattern layout | UIX-111 |
| 31 | Step-up measured from `auth_time` (`528a1dca`, `4570cf40`, AUN-021) | ✅ | `components/stepup/StepUpDialog.tsx`, `services/api/client.ts:206-217` | Elevated access token lives in page JS (row 47) | UIX-114 |
| 32 | Throttles keyed by tenant; strict per-IP credential limit; per-phone SMS throttle (`85a1e7d2`, `5fe3fbf0`, `fd7c0066`) | ⚠️ | `client.ts:114,220-233`: any 429 outside `/account` navigates to `/too-many-requests`, discarding an in-flight MFA challenge or SMS step | Inline, countdown, keep the step | UIX-107 |
| 33 | Lockout hardening (`d9d109df`) | ⚠️ | `pages/account-locked/AccountLockedPage.tsx:20-22` "Back to Login" drops the OAuth flow | Keep the flow context | UIX-106 |
| 34 | Magic-link send answers alike (`b319ff94`, AUN-006) | ✅ | `LoginForm.tsx:251-278` | — | — |
| 35 | CSRF on cookie refresh and logout (`9dfd2702`, AUN-012) | ✅ | `client.ts:60-90` | — | — |
| 36 | Cookie-mode responses omit bearer values (`04ec34c1`, AUN-008) | ⚠️ | ✅ login, register, MFA verify, magic link; ❌ SMS and recovery (rows 26-27); step-up returns an access token to JS by design | Rows 26-27; decide on step-up | UIX-102, UIX-114 |
| 37 | Token endpoint cookie delivery only for first-party clients (`7d0fdd77`) | ✅ | `services/api/oauth/index.ts:41-58` (surface client) | — | — |

## Tenancy, branding, account self-service

| # | Backend change | Status | Where | What is needed | Ticket |
|---|---|---|---|---|---|
| 38 | Suspended / inactive tenant admits no sign-in, 403 `tenant_unavailable` (`d14d62ac`, MTN-003) | ⚠️ | no code handles `tenant_unavailable` (grep). Login shows the backend sentence inline; an existing session's `/account` 403 becomes "anonymous"; a bootstrap failure is shown as "Service Unavailable / unable to connect" (`components/auth/AppBootstrap.tsx:117-119`) | A dedicated "this organisation's sign-in is unavailable" state, keyed on the code | UIX-104 |
| 39 | Public tenant / bootstrap no longer disclose status (`74567794`) | ✅ | `services/api/tenants/types.ts` | — | — |
| 40 | Branding lookup by internal id removed; by slug only (`7af7259c`, MTN-016) | ✅ | the SPA never used the id endpoint; branding comes from `GET /tenant?domain=` (`services/api/tenants/index.ts:26-40`) | Dead slug helpers remain (`tenants/index.ts:69-105`) | UIX-116 |
| 41 | Root tenant closed to self-registration (`2f819f06`, MTN-010) | ✅ | `postAuthRoute.ts:185-191`, `LoginForm.tsx:113` | — | — |
| 42 | Account deletion / erasure need a recent sign-in at any acr; `reauthentication_required` (`d43c5c6c`, IDP-020) | ⚠️ | `pages/account/erasure/ErasurePage.tsx:22,79-99` handles it, but "Sign in again" logs out to bare `/login`, losing the way back; `DELETE /account` (`internal/user/routes.go:98`) has no UI | Re-auth with `prompt=login`-style return; decide on immediate delete | UIX-115 |
| 43 | Erasure reaches soft-deleted accounts; subject told (`1a0d74f5`, `3134aac0`) | N/A | backend | Copy "within 30 days" (`ErasurePage.tsx:31,73`) unverified against retention config | UIX-115 |
| 44 | Cannot unlink the last sign-in method (`b62e6768`, IDP-035) | ✅ | `pages/account/identities/LinkedIdentitiesPage.tsx` hint on the only identity | — | — |
| 45 | Identifier changes end other sessions; phone codes throttled per user (`f55260ba`) | ✅ | `pages/account/security/ChangePasswordPage.tsx:60` reads `reauthentication_required` | — | — |
| 46 | Verified phone unique per tenant (`c9aeebf9`) | ⚠️ | `pages/account/phone/VerifyPhonePage.tsx` shows the generic message | Specific copy for the conflict | UIX-104 |
| 47 | Consent self-service (`d4aab0a3`): `GET /account/consents`, `POST /account/consents/withdraw` | ❌ | no client function or page (grep `consents`) | Add to the account area | UIX-115 |
| 48 | `DELETE /account/sessions/others` | ⚠️ | not used; sessions page has per-session and "all" | Use "sign out other devices" | UIX-115 |
| 49 | Step-up on phone change (`d4aab0a3`) | ✅ | global interceptor `client.ts:206-217` | — | — |
| 50 | Password policy: strength score, common-password, context words (`security/password_policy.go:499-545`) | ⚠️ | `components/form/passwordRules.ts:19-42` shows length/classes only; fallback min 12 vs backend fallback 8 + all classes | Show every enforced rule; one fallback | UIX-113 |
| 51 | Removed unused identity helpers (`a2bb0279`) | ⚠️ | more dead code remains | Finish the sweep | UIX-116 |

## Totals

✅ 22 · ⚠️ 19 · ❌ 9 · N/A 1 (of 51 rows).

The ❌ rows are the ones that break sign-in for a real relying party: forced password change (22), SMS and recovery-code sign-in (26, 27), `max_age` loop and `acr_values`/step-up at authorize (9, 10), and the RFC 6749 error text (6).
