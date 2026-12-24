# IDP-040: POST /invite accepts the address of a user who already has an account in the tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-19) |
| Mode | Backend |
| Component | `internal/invite/service_invite.go:134-300` (no check against `users`) |
| Standard | An action that cannot succeed is refused up front (409) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
Inviting the email of an existing user answers 200, stores a pending invitation and mails a link. The invitee cannot register that address again, so the link can never complete.

## Evidence
- C-INV-19: a seeded user's email → POST /invite 200; a `pending` invitation exists.

## Impact / failure scenario
The admin believes the person was invited; the person receives a dead link; the list shows a pending invitation forever.

## Recommended fix
Look the address up (case-insensitively, per tenant) and answer 409 "a user with this email already exists".

## Acceptance criteria
- [x] Inviting an existing user's address is refused with a 409 and creates nothing.
- [x] Case C-INV-19 passes without `knownBug`.

## Tests to add
- Go: service test. Remove the `knownBug('IDP-040', …)` line.

## Fix 2026-12-24
- `send` looks the address up among the tenant's users (`UserEmailReader`, case-insensitive, tenant scoped, adapter over `UserRepository.FindByEmailAndTenantID`) and answers 409 "a user with this email already exists" before anything is stored or mailed. It applies to every caller of `send`, including member invites.
- Tests: `TestInviteService_SendInvite_RefusesAnExistingUsersAddress`. C-INV-19 no longer carries `knownBug`.
