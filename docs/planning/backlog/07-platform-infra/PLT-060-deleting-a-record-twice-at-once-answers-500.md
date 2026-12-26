# PLT-060: Deleting a record twice at once answers 500; two themes can share a name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (production-mode server, identical requests sent at the same moment) |
| Mode | Both |
| Component | `internal/platform/database/base_repository.go`, `internal/platform/apperror/classify.go`, `internal/platform/config/db.go` |

## Summary
- A double click on Delete, or two admins deleting the same user, role or client, answered 500 to all but the first. The row was gone when the second request got to it, and that was read as a server fault. An update of a row deleted meanwhile did the same.
- Ten requests to create one branding theme at once made six with the same name. Only the service checked the name.
- The database logger of PLT-057 logged each refused duplicate as an error, although the caller gets a correct 409.

## Acceptance criteria
- [x] The later requests answer 404.
- [x] A tenant cannot have two themes with one name, in any letter case.
- [x] A refused duplicate and a caller that hung up are not logged as errors.

## Fix 2026-12-26
- `apperror.ErrGone` names a write whose row is gone. Any other lookup that finds nothing and is not handled stays a 500.
- Unique index `uq_branding_tenant_name` in the create migration; a development database needs a reset.

## Checked at the same time, no fault found
Ten identical requests at once: creating a user, role, service, API, permission, policy, client, tenant, identity provider and registration flow (one made, the others 409); assigning a role; signing up with one email; redeeming an authorization code, an MFA code, a reset link, a magic link and an invitation (one succeeds). Several at once: activating themes leaves one active, and removing super-admin from two admins leaves one. IP rules may repeat by design (C-SEC-206).
