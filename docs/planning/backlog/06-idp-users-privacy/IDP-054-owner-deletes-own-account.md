# IDP-054: The owner of a tenant can delete the own account and leave nobody in charge

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/user/service_account_deletion.go` |

## Summary
An administrator cannot delete the owner of a tenant. The owner could, from "Data & Privacy → Delete account", with only the password. The tenant then had no owner: nobody who can hand it on, and no way back once the account was erased. In the root tenant that is the whole installation.

GitHub, Google Workspace and Auth0 ask for the ownership to be handed over first.

## Acceptance criteria
- [x] Refused with 409 and the reason: transfer the ownership to another member first. Nothing is scheduled, no session ends.
- [x] When the ownership cannot be read, nothing is deleted.
- [x] After the transfer the former owner can delete the account.
