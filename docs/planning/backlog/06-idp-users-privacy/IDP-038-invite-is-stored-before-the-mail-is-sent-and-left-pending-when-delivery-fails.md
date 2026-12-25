# IDP-038: POST /invite stores the invitation before sending the mail: a delivery failure answers 500 and leaves a pending invitation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-09) |
| Mode | Backend |
| Component | `internal/invite/service_invite.go:134-300` (`send`: the transaction commits, then `sendInviteEmail`) |
| Standard | A failed send leaves no half-made record (or says so) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The invitation row is committed in `RunInTx`; the mail is sent after the commit. When the SMTP server refuses the recipient (or email is not configured) the handler answers 500 "Failed to send invite", yet the invitation stays `pending` in the list with a link nobody received. Retrying Send Invite creates a second one (IDP-039).

## Evidence
- C-INV-09: the mail sink answers `550` for the recipient; POST /invite → 500; `GET /invite` lists the address as `pending`.
- The first probe of this lane (no email provider configured) showed the same.

## Impact / failure scenario
The admin is told it failed, but the invitation exists and can be resent; the list shows an invitation that was never delivered. With UIX-245 each failed attempt leaves two.

## Recommended fix
Send the mail inside the transaction (roll back on failure), or mark the row `failed` and say so in the response so the admin can resend. Prefer rollback.

## Acceptance criteria
- [x] A delivery failure leaves no pending invitation.
- [x] Case C-INV-09 passes without `knownBug`.

## Tests to add
- Go: service test with a failing mailer. Remove the `knownBug('IDP-038', …)` line.

## Fix 2026-12-23
- Fixed on `main` with TEN-030 (6f1cebd): `send` refuses an invite when no email delivery is set up, and removes the invitation it stored when the mail then fails to go out (the first of the two options in the recommendation is not needed: the row never stays `pending`).
- Tests: the invite service tests of that change (failing mailer deletes the invite). C-INV-09 no longer carries `knownBug`.
