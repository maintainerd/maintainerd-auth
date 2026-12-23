# MTN-023: `end_session` on one tenant's host accepts an ID-token hint issued by another tenant, redirects to its logout URI and revokes that tenant's session

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/oauth/handler_session.go` (`EndSession`), `internal/oauth/service_session*.go` |
| Standard | Cross-tenant isolation (docs/qa/README.md case I) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
A request to `https://<tenant-b>.identity…/api/v1/oauth/end_session?id_token_hint=<token of tenant A>&post_logout_redirect_uri=<A's registered logout URI>` answers 302 to tenant A's relying party and ends tenant A's server-side session (the A browser is signed out on its next request). The request host's tenant is not compared with the hint's.

## Evidence
- Case I-OUT-10: sign in on the system tenant through a client of ours, call `end_session` with the hint on a second tenant's host (no cookies): 302 to the relying party; afterwards `/account/profile` on the system host shows the sign-in form.

## Impact / failure scenario
An ID token (which relying parties and browsers handle) can be used from any tenant host to sign a person out of another tenant. The same call on the right host does the same, so the hint is a bearer capability; the cross-host acceptance removes the one binding that limited it.

## Recommended fix
Resolve the tenant from the host (as the other public routes do) and refuse a hint whose `iss`, client or tenant is not that tenant's, answering with the refused landing.

## Acceptance criteria
- [ ] A hint from another tenant is refused on this tenant's host and ends nothing.
- [ ] Case I-OUT-10 passes without `knownBug`.

## Tests to add
- Remove `knownBug('MTN-023', …)` from I-OUT-10 in `web/e2e/tests/identity/logout/logout.spec.ts`.

## Fix 2026-12-23
- `EndSession` and `FrontchannelLogoutURIs` compare the tenant of the hint's client (its `aud`) with the tenant of the request host (`resolveRequestTenantID`, as `/oauth/authorize` does). A hint from another tenant is treated as no hint: nothing is ended or revoked, its client does not authorise the redirect, and the front-channel RPs are not listed. The same check guards `post_logout_redirect_uri` against a client of another tenant.
- Tests: `TestOAuthSessionService_EndSession_HintFromAnotherTenantIsNoHint`, `TestOAuthSessionService_FrontchannelLogoutURIs_OtherTenantHint`; integration `TestEndSession_HintOfAnotherTenantEndsNothing` (two tenants). I-OUT-10 no longer carries `knownBug`.
