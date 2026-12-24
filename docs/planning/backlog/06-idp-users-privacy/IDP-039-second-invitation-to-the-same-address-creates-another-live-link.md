# IDP-039: A second invitation to an address that already has a pending one, in any letter case, is stored next to it: two live links

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-11, C-INV-18) |
| Mode | Backend |
| Component | `internal/invite/service_invite.go:134-300`, `internal/invite/repository_invite.go` (no pending-uniqueness check). Case handling: AUN-005 |
| Standard | A duplicate is refused or replaces the earlier one (docs/qa/README.md, case E) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
Inviting `a@x.test` twice, or `a@x.test` and `A@X.TEST`, creates two pending invitations with two valid signed links. Resend exists to refresh a link; nothing stops a duplicate, and nothing says the address was already invited.

## Evidence
- C-INV-11: POST /invite twice for one address: 200 both; `GET /invite` lists two `pending` rows.
- C-INV-18: the same with the second address upper-cased.

## Impact / failure scenario
Several valid links for one mailbox; the list is cluttered; revoking one leaves the other usable. AUN-005 (case-sensitive addresses) is the same root for the case variant.

## Recommended fix
Refuse (409 "already invited") or reuse and resend the pending invitation for the same canonical address; compare `lower(email)`.

## Acceptance criteria
- [x] One pending invitation per address (case-insensitive) and tenant.
- [x] Cases C-INV-11 and C-INV-18 pass without `knownBug`.

## Tests to add
- Go: service test for a second send. Remove the two `knownBug('IDP-039', …)` lines.

## Fix 2026-12-24
- `send` now refuses (409) an address that already has a live pending invitation in the tenant, compared with `lower(invited_email)` (`InviteRepository.FindPendingByEmail`, checked inside the same transaction as the insert). An expired pending invitation is not live and does not block a new one; resend remains the way to refresh a link.
- Tests: `TestInviteService_SendInvite_RefusesAnAddressWithAPendingInvite`, `TestInviteRepository_FindPendingByEmail`. C-INV-11 and C-INV-18 no longer carry `knownBug`.
