# OAU-014: prompt=login, prompt=consent and prompt=select_account are rejected with a non-OAuth 400

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/validation_authorize.go`, `internal/oauth/service_authorize.go` |
| Standard | OIDC Core §3.1.2.1 (`prompt`), §11 (offline_access requires `prompt=consent`), RFC 6749 §4.1.2.1 |

## Summary
The authorize validator only admits `prompt=none`. Any other OIDC-defined value — including space-delimited combinations — fails DTO validation and is answered with the generic `{"success":false,"error":"Validation failed"}` envelope, shown on the IdP error page. OIDC Core §11 says a client requesting `offline_access` MUST use `prompt=consent`, so spec-following RPs that want refresh tokens cannot authorize at all, and RPs that force re-authentication (`prompt=login`, common for step-up / "switch account") fail.

## Evidence
`internal/oauth/validation_authorize.go:90-93`:
```go
validation.Field(&r.Prompt,
    validation.When(r.Prompt != "",
        validation.In("none").Error("only prompt=none is supported"),
    ),
),
```
`internal/oauth/handler_authorize.go:85-88` turns this into `resp.ValidationError` (not an OAuth error, not redirected). No test covers other prompt values (`grep` over `internal/oauth/*_test.go`); introduced in `ac943e52`.

## Impact / failure scenario
- Auth.js provider configured with `authorization: { params: { scope: "openid offline_access", prompt: "consent" } }` (the documented pattern for refresh tokens) → login always fails.
- An RP calling `signinRedirect({ prompt: "login" })` to force re-auth before a sensitive action → error page.

## Root cause
Only the silent-auth half of the `prompt` parameter was implemented.

## Recommended fix
Parse `prompt` as a space-delimited set; reject `none` combined with anything else (`invalid_request`). Semantics:
- `login`: treat like `max_age=0` — require a fresh authentication (`login_required` to the SPA, which re-prompts, then continues).
- `consent`: always create a consent challenge for clients that require consent (first-party clients may skip by policy).
- `select_account`: render the account chooser if multiple sessions exist; otherwise behave like `login`.
Unsupported values → `invalid_request` delivered via redirect (OAU-013). Advertise `prompt_values_supported` in discovery.

## Acceptance criteria
- [ ] `prompt=consent` (alone or with `login`) succeeds and shows the consent screen.
- [ ] `prompt=login` forces re-authentication even with a live session; the resulting `auth_time` is fresh.
- [ ] `prompt=none login` → `invalid_request`.

## Tests to add
- Validation tests per value and combination.
- Service test: `prompt=login` with an old session → `login_required`; `prompt=consent` with an existing grant → consent challenge.

## Related
OAU-013 (error redirection), OAU-015 (error shapes), OAU-030 (discovery `prompt_values_supported`).

## Fix 2026-11-28
- `prompt` is validated as a space-delimited set of none/login/consent/select_account; `none` must be alone (`validatePrompt`). Discovery advertises `prompt_values_supported`.
- `consent`: a consent challenge is created even when a grant covers the scopes (clients with `require_consent`).
- `login` / `select_account` (no account chooser exists, so it behaves as login): the existing session never answers. The request is persisted with its prompt (new column `oauth_authorize_requests.prompt`) and `login_required` carries its `request_id`; `ContinueAuthorize` finishes it only for a session whose `auth_time` is not older than the request, otherwise `login_required`. `consent` survives the continuation; login/select_account do not (no loop).
- DB: `ALTER TABLE oauth_authorize_requests ADD COLUMN prompt VARCHAR(64);`
- Tests: `TestAuthorizeRequest_PromptValues`, `TestAuthorize_PromptConsentForcesTheConsentScreen`, `TestAuthorizeHandler_PromptLoginWithSessionAsksForLogin`, `TestContinueAuthorize_PromptLoginNeedsAFreshLogin` (all failed before the fix).
- Open: if the SPA's login route auto-continues when a session already exists, the user sees `login_required` from continue instead of a login form; the SPA must show the form for this case. Not checked (no npm).

## Fix 2026-11-28 (sweep)
- Not changed. The SPA behaviour on `login_required` with an existing session needs the identity app's test run (no npm in this sweep).

## Fix 2026-11-28 (sweep 4)
- Checked the SPA: `resolveGuardRedirect` sent a signed-in user on `/login` to `/login-success?request_id=…`, whose continuation answers `login_required` for `prompt=login`/`select_account` — a dead end. The guard now lets `/login` render when its query has `prompt` containing `login` or `select_account` (the login route carries the authorize query) or an `mfa_challenge`. After the fresh login, `request_id` continues as before.
- Test: `postAuthRoute.test.ts` "shows the login form over a session when the authorize request asked prompt=login (OAU-014)". Unverified (npm not run).
