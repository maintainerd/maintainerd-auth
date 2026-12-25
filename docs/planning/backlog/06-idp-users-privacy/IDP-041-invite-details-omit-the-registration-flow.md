# IDP-041: GET /invite/{id} omits the registration flow the list returns, so the details page calls a flow invitation "Default registration"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-65) |
| Mode | Backend |
| Component | `internal/invite/handler_invite.go` (Get response DTO), `web/console/src/pages/invitations/details/InviteDetailsPage.tsx:46-52` |
| Standard | The details of a resource show what the list shows |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
`GET /invite` returns `registration_flow_id` and `registration_flow_name` per invitation; `GET /invite/{id}` returns neither. The details page reads the single response and prints "Default registration" and "Onboards via default registration" for an invitation that onboards through a flow with roles.

## Evidence
- C-INV-65: invite with a flow; the list row carries the flow name; `GET /invite/{id}` returns only `invite_id`, `invited_email`, `status`, `expires_at`, `used_at`, `created_at`; the details page says "Default registration".

## Impact / failure scenario
An admin reviewing an invitation is told it grants only the registered role when it grants the flow's roles.

## Recommended fix
Return the same DTO from both routes.

## Acceptance criteria
- [x] The details page names the invitation's flow.
- [x] Case C-INV-65 passes without `knownBug`.

## Tests to add
- Go: handler test for Get. Remove the `knownBug('IDP-041', …)` line.

## Fix 2026-12-24
- Root cause: `GetByUUID` read the invite without the `RegistrationFlow` preload that `FindAllByTenantID` applies, so the shared DTO had no flow. The service now preloads it; the handler already used the same DTO for both routes. The details page needed no change.
- Tests: `TestInviteService_GetByUUID_PreloadsTheRegistrationFlow`. C-INV-65 no longer carries `knownBug`.
