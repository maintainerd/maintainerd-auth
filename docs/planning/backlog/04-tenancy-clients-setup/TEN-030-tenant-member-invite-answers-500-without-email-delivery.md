# TEN-030: Inviting a tenant member answers a bare 500 "Failed to invite member" when no email delivery is configured

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-84) |
| Mode | Both |
| Component | `internal/tenant/service_member.go` (invite path: `failed to send invite email: email: no active email_config for tenant … or system tenant`), `web/console/src/pages/tenants/details/members/MemberRoleDialogs.tsx` |
| Standard | A failure the operator can fix is reported as such (docs/qa/README.md case G) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
`POST /tenants/<id>/members/invites` renders and sends an invitation email. When neither the tenant nor the system tenant has an active email config (a fresh install), the service error is wrapped as an internal error and the API answers `500 {"error":"Failed to invite member"}`. The dialog toasts that sentence; nothing says that email delivery has to be configured first.

## Evidence
- Case C-TEN-84: on the QA stack (no email provider) a valid invitation is answered 500; the server log reads `failed to send invite email: email: no active email_config for tenant 135 or system tenant`.
- The Invites page already reads `GET /email-config/status`; the member invite dialog does not.

## Impact / failure scenario
A new deployment's first attempt to invite someone fails with an unactionable error and a 500 in the logs.

## Recommended fix
Check the email status before sending and answer a 4xx naming the fix ("configure email delivery under Messaging"), and have the dialog read `/email-config/status` as the Invites page does.

## Acceptance criteria
- [ ] An invitation with no email delivery configured is answered with a 4xx that says so, and the dialog shows it.
- [ ] Case C-TEN-84 passes without `knownBug`; a real happy-path invite case is added once the QA stack configures a test-mode email provider.

## Tests to add
- Go: service test for the unconfigured provider. Remove the `knownBug('TEN-030', …)` line from C-TEN-84 in `web/e2e/tests/console/tenants/members.spec.ts`.
