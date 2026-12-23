# AUN-030: The identity-link callback answers 401 for an unknown or used state, and the client retries it

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-116) |
| Mode | Both |
| Component | `internal/idp/handler_federation.go` (`CompleteIdentityLink`), `web/identity/src/services/api/client.ts` (401 handling) |
| Standard | RFC 9110 §15.5.2: 401 means the request lacks valid authentication; the session here is valid |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
`POST /account/identities/link/callback` with a state that was never started (or was already used) answers `401 {"error":"this link request is no longer valid"}`. The caller is signed in; the problem is the request, not the credential. The identity client treats a 401 as an expired session, so it retries the callback once (two POSTs reach the server for one return) and, depending on the refresh answer, can push the person to sign-in.

## Evidence
- Case I-ACC-116: `POST …/link/callback {"state":"never-started","code":"x",…}` → 401.
- Opening `/account/identities?code=never-issued&state=never-started` in a browser: two callback responses, both 401, then the toast "this link request is no longer valid".

## Impact / failure scenario
A stale or replayed provider return (back button, reload of the return URL) produces a spurious refresh cycle and a misleading status; log and alert rules keyed on 401 count it as an authentication failure.

## Recommended fix
Answer 400 (or 404/410 for an expired link request) and keep 401 for a missing or invalid access token.

## Acceptance criteria
- [ ] An unknown or used state answers 4xx other than 401/403 and the client sends the callback once.
- [ ] Case I-ACC-116 passes without `knownBug`.

## Tests to add
- Go: handler test for the status. Remove the `knownBug('AUN-030', …)` line in `web/e2e/tests/identity/account/identities.spec.ts`.
