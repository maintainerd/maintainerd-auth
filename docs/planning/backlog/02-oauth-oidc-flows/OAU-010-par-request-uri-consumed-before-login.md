# OAU-010: A PAR request_uri is consumed by the first unauthenticated /authorize call, so PAR fails whenever the user still has to log in

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_authorize.go`, `internal/oauth/service_par.go`, `internal/oauth/repository_par_request.go`, `web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx` (in-flight file) |
| Standard | RFC 9126 §4 (request_uri is single-use but the AS must bind the authorization request to the user-agent for the interaction), RFC 9126 §2.2 |

## Summary
`Authorize` resolves `request_uri` before checking for a session and `ConsumeRequestURI` marks the PAR row used immediately. With no session the handler answers `login_required` (no `request_id` except on the signup path); the identity SPA sends the user to log in and then re-issues `/authorize` with the same `request_uri`, which now fails with `invalid_request: request_uri not found or already used`. PAR therefore only works for users who already have an IdP session.

## Evidence
`internal/oauth/handler_authorize.go:76-83` (before any session check):
```go
if req.RequestURI != "" {
    pushed, oerr := h.resolvePushedRequest(r, req)
    ...
    req = *pushed
}
```
`internal/oauth/service_par.go:197-202` marks it used; `internal/oauth/repository_par_request.go` `FindByRequestURIHash` filters `used = false`.
`internal/oauth/handler_authorize.go:110-138` — no session → `login_required`; a continuation handle (`RequestID`) is only created for `screen_hint=signup` (`:115-131`).
`web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx:139-155` navigates to login with the original query (still containing `request_uri`) and later re-runs `/authorize`.
Tests `internal/oauth/handler_authorize_par_test.go:41-90` cover only the session-present path.

## Impact / failure scenario
RP using PAR (oauth4webapi/openid-client `pushedAuthorizationRequest`, Spring Authorization Server clients, FAPI profiles) → user without an existing IdP session → login page → after login: "request_uri not found or already used" error page; the RP never gets a code. PAR's 90 s TTL (`service_par.go:24`) also expires during a normal login.

## Root cause
The request_uri is treated as the long-lived handle for the whole interaction instead of being exchanged once for an AS-side, browser-bound authorization request.

## Recommended fix
On first redemption, convert the pushed request into a persisted, browser-bound `OAuthAuthorizeRequest` (the mechanism `PrepareAuthorizeSignup` / `ContinueAuthorize` already implements, including the binding cookie) and return its `request_id` on every `login_required`/`consent_required` response, for login as well as signup; the SPA resumes via `/authorize/continue`. Mark the PAR row used at that conversion. Alternative: only consume the PAR row when a code or consent challenge is actually issued (simpler, but keeps the 90 s TTL problem).

## Acceptance criteria
- [ ] PAR + authorization-code flow succeeds for a user with no existing session (login, then MFA, then consent).
- [ ] A request_uri cannot be redeemed twice to produce two codes.
- [ ] The resumed request uses exactly the pushed parameters.

## Tests to add
- Handler test: request_uri with no session → `login_required` with `request_id`; continue after login → code with the pushed `state`/`code_challenge`.
- Replay test: second redemption of the same request_uri → `invalid_request`.

## Related
OAU-018 (PAR drops parameters), OAU-017 (PAR client authentication), OAU-013 (SPA error handling).

## Fix 2026-11-28
- `handler_authorize.go`: with no session, a pushed (PAR) request is persisted as a browser-bound pending authorize request (the same `PrepareAuthorizeSignup` + binding cookie the signup path uses, now `askForLoginAndResume`), and `login_required` carries its `request_id`. The identity SPA already threads `request_id` through login and resumes via `/authorize/continue`, so the spent `request_uri` is never re-run. `prompt=none` keeps the plain error.
- The PAR row is still consumed once at first redemption, so a request_uri cannot produce two codes.
- Note: the persisted request keeps response_type, scope, state, nonce, PKCE, audience and (OAU-014) prompt; acr_values/max_age/login_hint are not persisted (same as the signup continuation).
- Test: `TestOAuthAuthorizeHandler_PARWithoutSessionPersistsTheRequest` (failed before the fix).
