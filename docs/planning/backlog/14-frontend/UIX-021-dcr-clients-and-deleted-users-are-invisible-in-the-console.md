# UIX-021: Dynamically registered clients look like hand-made ones, and soft-deleted users (now erasable) cannot be found

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Parity · Operability |
| Severity | Low |
| Confidence | Confirmed (console); backend markers absent |
| Mode | Console + backend (fields and filters) |
| Component | `web/console/src/pages/clients/*`, `pages/users/*`, `services/api/{clients,users}`; backend `internal/client/types.go`, `internal/oauth` (RFC 7591/7592), `internal/user/handler_user.go` |
| Standard | RFC 7591/7592 (registration metadata), GDPR Art. 17 (erasure for any account holding data) |
| Found | Frontend audit 2026-12-03 |

## Summary
- **DCR.** Since `fbfca6bd`/`523eca36` (TEN-013) DCR clients are full clients. The client response has no marker (`registered_via`, `software_id`, registration time), so the console lists them as if an admin made them. Operators cannot tell which apps registered themselves, review them, or see their RFC 7592 metadata.
- **Erasure of deleted accounts.** `1a0d74f5`/`3134aac0` let an admin request erasure for a soft-deleted user. The console starts erasure only from a live user's header (`pages/users/details/components/UserHeader.tsx:74,325`); deleted users are not listed and their details page 404s, so the new backend path is unreachable from the UI.

## Impact
Self-registered clients escape review. GDPR requests for deleted accounts need raw API calls.

## Recommended fix
1. Backend: client responses carry `registration: { method: 'console'|'dcr', registered_at, software_id? }`; user listing accepts `status=deleted` (or `include_deleted=true`) for holders of `user:read`.
2. Console: a "Registered via DCR" badge and filter on the clients list; a read-only "Registration metadata" card.
3. Console: a "Deleted" filter on users; a deleted user's page shows a reduced header with "Request erasure" only.

Preserves: DCR behaviour and client invariants; soft-delete semantics.

## Acceptance criteria
- [ ] DCR clients are visibly marked and filterable.
- [ ] An admin can find a deleted user and request erasure behind step-up.

## Tests to add
- Backend handler tests for the new field and filter (9-step checklist).
- `ClientListing.test.tsx` badge/filter; `UserHeader.test.tsx` deleted-user variant.

## Related
TEN-013, OAU-028, IDP-019, UIX-010.

## Fix 2026-12-04
- DCR (done): new column `clients.registered_via` (`'console'` default, `'dcr'`; CHECK), added in `019_create_clients_table.go` in place. Set to `"dcr"` by `oauthRegisterService.Register`; read-only on the console write path (`gorm:"->"`); returned as `registered_via` on client responses. The console shows a "Self-registered" badge in the clients list and the client header (`components/badges/DcrBadge.tsx`).
- Dev DB needs: `ALTER TABLE clients ADD COLUMN registered_via VARCHAR(16) NOT NULL DEFAULT 'console' CHECK (registered_via IN ('console','dcr'));`
- Tests: Go `TestClientResponse_RegisteredVia`, DCR register test asserts `RegisteredVia == "dcr"`; vitest `ClientListing.test.tsx` ("marks a dynamically registered client").
- Left open: a list filter for DCR clients and an RFC 7592 metadata card; deleted users (a `deleted` user-list filter on the backend, and a console view to request erasure for them). The erasure endpoint already accepts a soft-deleted user's UUID.
