# OAU-018: PAR stores only eight parameters; audience/resource, max_age, acr_values, prompt and login_hint are silently dropped

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_par.go`, `internal/oauth/service_par.go`, `internal/oauth/model_par_request.go`, `internal/oauth/handler_authorize.go` |
| Standard | RFC 9126 §2.1 (all authorization request parameters may be pushed), OIDC Core §3.1.2.1 (`max_age` MUST be honoured), RFC 8707 |

## Summary
`POST /oauth/par` reads only `response_type, client_id, redirect_uri, scope, state, nonce, code_challenge, code_challenge_method`. When the request_uri is redeemed, `/authorize` replaces the query wholesale with that reduced set (correct per RFC 9126), so anything else the client pushed — `audience`/`resource`, `max_age`, `acr_values`, `prompt`, `login_hint`, `ui_locales`, `idp_hint`, `screen_hint` — is lost without an error. Security-relevant requests (re-authentication, step-up) are ignored, and API-audience tokens become client-audience tokens.

## Evidence
`internal/oauth/handler_par.go:26-35`:
```go
req := OAuthPARRequestDTO{
    ResponseType:        r.FormValue("response_type"),
    ClientID:            r.FormValue("client_id"),
    RedirectURI:         r.FormValue("redirect_uri"),
    Scope:               r.FormValue("scope"),
    State:               r.FormValue("state"),
    Nonce:               r.FormValue("nonce"),
    CodeChallenge:       r.FormValue("code_challenge"),
    CodeChallengeMethod: r.FormValue("code_challenge_method"),
}
```
`internal/oauth/service_par.go:125-140` persists the same fields; `:214-223` returns a DTO with no Audience/Resource/MaxAge/ACRValues/Prompt/LoginHint. `internal/oauth/handler_authorize.go:71-83` replaces the request with it. PAR also never validates `response_type` against the client or the audience against `client_apis` at push time.

## Impact / failure scenario
- RP pushes `acr_values=2` (MFA) → code issued from a single-factor session with no `step_up_required`.
- RP pushes `max_age=0` for a sensitive action → code issued from a stale session; OIDC Core requires re-authentication.
- RP pushes `audience=https://api…` → token `aud=<client_id>` → API rejects.

## Root cause
The PAR model was designed for the minimal code-flow parameter set and not kept in sync with `OAuthAuthorizeRequestDTO`.

## Recommended fix
Persist the complete authorization request (e.g. a `params JSONB` column on `oauth_par_requests`, editing its create migration in place per the create-only rule), validate it at push time with the same rules as `/authorize` (`Validate()`, PKCE policy, scopes, redirect, `resolveRequestedAudience`, response_type), and reconstruct the full `OAuthAuthorizeRequestDTO` on consume. Reject `request` (JAR) inside PAR explicitly.

## Acceptance criteria
- [ ] Every parameter accepted by `/authorize` round-trips through PAR.
- [ ] `max_age`/`acr_values` pushed via PAR are enforced exactly as on a plain authorize request.
- [ ] Invalid audience at push → `invalid_target` from `/par`.

## Tests to add
- Push with `audience`, `max_age=0`, `acr_values=2`, `prompt=none` → consume returns them; authorize enforces them.

## Related
OAU-010 (request_uri consumed before login), OAU-017 (PAR client authentication), OAU-011 (audience).

## Re-audit 2026-11-28
PAR also uses its own redirect matcher: `validateClientRedirectURI` (`internal/oauth/service_par.go`, ~`:235-245`) is exact-string only, while `/authorize` uses `clientpkg.MatchClientRedirectURI` with the RFC 8252 loopback-port rule (`internal/client/redirect_match.go:29-76`). A native app on an ephemeral loopback port passes `/authorize` but fails at `/oauth/par`. Same root cause (PAR re-implements authorize validation); the fix should call the shared matcher.

## Fix 2026-11-28
- **Shared redirect matcher.** `validateClientRedirectURI` (`service_par.go`) now wraps `clientpkg.MatchClientRedirectURI`, and `oauthAuthorizeService.validateRedirectURI` delegates to it, so PAR and `/authorize` use one matcher (exact match + RFC 8252 loopback-port rule). The PAR-only exact-string matcher is gone.
- **Audience carried.** `/oauth/par` reads `audience`/`resource`; `Push` validates them with `resolveRequestedAudience` (unregistered API → `invalid_target` at push) and stores the resolved API in the new `oauth_par_requests.audience` column; `ConsumeRequestURI` returns it, so the code and token `aud` are the API.
- Preserved: RFC 9126 §4 wholesale replacement of the query by the pushed request; all existing PAR checks.
- Migration: `065_create_oauth_par_requests_table.go` gains `audience TEXT`. Existing dev DB: `ALTER TABLE oauth_par_requests ADD COLUMN audience TEXT;`
- Tests: `TestValidateClientRedirectURI_LoopbackPort`, `TestOAuthPARService_Audience/{push_stores_the_validated_audience,consume_returns_the_stored_audience}`. All fail against the old code (overlay).
- Left open: `max_age`, `acr_values`, `prompt`, `login_hint`, `ui_locales`, `idp_hint`, `screen_hint` still not pushed; `response_type` not checked against the client at push.

## Fix 2026-11-28 (sweep)
- Not changed. Pushing `max_age`, `acr_values`, `prompt`, `login_hint`, `ui_locales`, `idp_hint`, `screen_hint` needs columns on the PAR request table (migrations are another fixer's area this sweep).

## Fix 2026-11-28 (sweep 4)
- `/oauth/par` now reads `prompt`, `max_age`, `acr_values`, `login_hint`, `ui_locales`, `idp_hint`, `screen_hint`; `Push` stores the non-empty ones in the new `oauth_par_requests.extra_params` JSONB column and `ConsumeRequestURI` puts them back on the authorize request, where `Validate` checks them as for a plain `/authorize`.
- `Push` refuses a `response_type` the client does not allow (`unsupported_response_type`), as `/authorize` does. `clientSupportsResponseType` is now a package function shared by authorize, broker and PAR.
- Migration: `065_create_oauth_par_requests_table.go` gains `extra_params JSONB NOT NULL DEFAULT '{}'`. Existing dev DB: `ALTER TABLE oauth_par_requests ADD COLUMN extra_params JSONB NOT NULL DEFAULT '{}';`
- Tests: `TestOAuthPARService_Audience/push_stores_the_validated_audience` (asserts the pushed params), `/push_refuses_a_response_type_the_client_does_not_allow`, `/consume_returns_the_stored_audience` (asserts prompt/idp_hint/ui_locales). All fail on the old code.
