# UIX-103: `max_age` sends the browser into a redirect loop, `acr_values` / required MFA dead-ends on a raw `step_up_required`, and `login_hint` is ignored

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; not run) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx`, `web/identity/src/utils/postAuthRoute.ts`, `web/identity/src/utils/oauthContinuation.ts`, `web/identity/src/pages/login/components/LoginForm.tsx`, `internal/oauth/handler_authorize.go`, `internal/oauth/service_authorize.go` |
| Standard | OIDC Core 1.0 §3.1.2.1 (`max_age`, `acr_values`, `login_hint`), §3.1.2.3 |
| Found | Frontend audit 2026-12-03 |

## Summary
The backend now enforces `max_age` and `acr_values` at `/oauth/authorize` (`enforceRequestedAuthContext`), and a tenant or client with `RequiredACR=2` answers `step_up_required`. The hosted login handles neither:
- **`max_age` exceeded** → backend `login_required` without a `request_id` → SPA navigates to `/login?…&return_to=/oauth/authorize?…` → the guard sees a live session and sends it to `/login-success` → the continuation re-opens `/oauth/authorize` → `login_required` again. **Infinite loop**, one backend call per turn.
- **`step_up_required`** (acr=1 session, RP asked `acr_values=2` or the tenant enforces MFA) → the SPA shows its error card with the bare text `step_up_required`. No way forward.
- **`login_hint`** is never read; the identifier field is empty.

## Evidence
- Backend `internal/oauth/service_authorize.go:507-514` returns `NewOAuthLoginRequired("re-authentication required")` for `max_age`; only `promptWantsLogin` and signup go through `askForLoginAndResume` (`handler_authorize.go:128-148`), so there is no `request_id`.
- SPA `OAuthAuthorizePage.tsx:139-156` → `oauthLoginRoute` stores `return_to` in sessionStorage (`utils/oauthRedirect.ts:163-173`).
- Guard `utils/postAuthRoute.ts:61-66,197`: `/login` renders over a session only for `prompt=login|select_account` or `mfa_challenge`, not `max_age`.
- `LoginSuccessPage.tsx:46-53` → `resumeOAuthContinuation` → `consumeOAuthReturnTo` → `navigate('/oauth/authorize?…')` (`utils/oauthContinuation.ts:141-145`).
- `step_up_required` is kept with the hosted login by design (`service_authorize.go:432`) but `OAuthAuthorizePage.tsx:136-159` has no branch for it; `setError(err.message)` shows the code.
- Backend defect on the same path: the tenant step-up freshness check uses `iat`, not `auth_time` (`service_authorize.go:325`), the AUN-021 bug that `528a1dca` fixed elsewhere: any refresh makes a stale MFA look fresh.
- `grep -rn login_hint web/identity/src` → no matches.

## Impact
Any relying party that sends `max_age` (common for banking/admin apps) hangs its users in a redirect loop; any that sends `acr_values` for MFA, or any MFA-enforced tenant user with an older single-factor session, gets a dead end. Both are standard OIDC knobs SDKs expose directly.

## Root cause
The SPA's "show the login form over a session" rule is keyed on `prompt`, not on "authorize asked for interaction"; step-up was built for the account API (axios interceptor) but not for the authorize page.

## Recommended fix
1. Backend: every interactive `login_required` (no session, `prompt=login`, `max_age`) goes through `askForLoginAndResume`, so it carries a `request_id`; `ContinueAuthorize` re-checks `max_age` against the new `auth_time` (as it does for `prompt=login`).
2. SPA: when authorize answers `login_required` with a `request_id`, navigate to `/login?request_id=…&force=1` (or reuse `prompt=login`) and let `loginMustRender` honour it, so the form shows over a live session. Pre-fill the identifier from the session's username for re-authentication ("Continue as …").
3. SPA: on `step_up_required`, run the MFA ceremony in place (reuse `StepUpDialog` or the login MFA step against a step-up challenge) and then re-run authorize; if the user has no factor, show an enrolment path (tenant `grace_period_days`) instead of an error.
4. Backend: use `auth_time` at `service_authorize.go:325`.
5. Pre-fill the identifier from `login_hint` (and keep it in the flow context, UIX-106).
6. Add a loop breaker: `LoginSuccessPage` refuses to resume the same `return_to` twice within a few seconds and shows an error instead.

## Acceptance criteria
- [ ] `max_age=0` with a live session shows the login form once, then returns a code whose ID token `auth_time` is new.
- [ ] `acr_values=2` with an acr=1 session asks for the second factor and then returns a code with `acr=2`.
- [ ] `login_hint=alice@example.com` pre-fills the identifier.
- [ ] No sequence of authorize answers can produce a redirect loop.

## Tests to add
- Backend: `max_age` login_required carries `request_id`; continue enforces the new `auth_time`; tenant step-up uses `auth_time`.
- SPA: `OAuthAuthorizePage` tests for `login_required`+session, `step_up_required`, `login_hint`; guard test for the forced-login flag.

## Related
OAU-014, OAU-037, AUN-021, UIX-104, UIX-106, UIX-118.

## Fix 2026-12-03
Root cause: authorize answered a stale session (`max_age`) with a bare `login_required` (no `request_id`) and the SPA only renders `/login` over a session for `prompt=login`, so login → `/login-success` → authorize looped; `step_up_required` had no SPA branch; `login_hint` was never read; and the tenant/client step-up check measured freshness from `iat`.

Changes:
- Backend `internal/oauth/handler_authorize.go`: when `Authorize` answers `login_required` for a live session (and `prompt` is not `none`), the request goes through `askForLoginAndResume`, so it is persisted, browser-bound and answered with a `request_id`.
- Backend `oauth_authorize_requests` gained `acr_values` and `max_age` (create migration 069 edited in place + model); `PrepareAuthorizeSignup` stores them and `ContinueAuthorize` re-applies them to the resumed request, so the session that finishes the request must satisfy them (previously both were dropped on every resumed request: PAR, signup, prompt=login).
- Backend `service_authorize.go`: step-up freshness uses `middleware.StepUpIsFresh` (auth_time, fail closed), AUN-021 remainder.
- Backend `internal/mfa/service_mfa.go`: `VerifyStepUp` raises the browser session row (`user_sessions` acr 2, amr ∪ factor, auth_time now, best effort), so an authorize code minted after the hosted login's step-up asserts acr 2 (OAuth tokens read acr/amr/auth_time from the session row). This is the Keycloak "session level of authentication" behaviour.
- SPA `OAuthAuthorizePage`: `login_required` over a live session navigates to `/login?…&prompt=login&request_id=…` (the guard renders the form, LoginForm pre-fills the session's email); `step_up_required` runs `requestStepUp()` in place and retries authorize once with the elevated token; a cancelled or impossible step-up shows "Two-step verification required" with "Try again" and "Set up two-step verification" (no raw code). Never interactive for `prompt=none`.
- SPA `LoginForm` pre-fills the identifier from `login_hint`. `resumeOAuthContinuation` has a loop breaker (same return_to twice within 10 s → stop, land on the account). New `services/api/errors.ts` `oauthErrorCode()` (extended by UIX-104).

DB: an existing dev DB needs `ALTER TABLE oauth_authorize_requests ADD COLUMN acr_values VARCHAR(255), ADD COLUMN max_age BIGINT;`.

Product note: with auth_time, a step-up client (`required_acr=2`) re-asks for the second factor once the tenant step-up TTL (default 5 min) has passed since the last factor; the hosted login now handles that in place.

Tests (each fails with the fix reverted):
- Go: `TestAuthorize_StepUpFreshnessUsesAuthTime` (refreshed iat over old MFA, missing auth_time, recent factor), `TestAuthorizeHandler_MaxAgeStaleSessionAsksForResumableLogin`, `TestContinueAuthorize_EnforcesPersistedMaxAge`, `TestMFAService_ElevateSession`, `TestMFAService_ElevateSession_NoSession`.
- SPA: `pages/oauth/authorize/OAuthAuthorizePage.test.tsx` (forced login with request_id, no force without session, step-up retry with elevated token, enrolment screen), `LoginForm.test.tsx` login_hint, `utils/oauthContinuation.test.ts` loop breaker.
