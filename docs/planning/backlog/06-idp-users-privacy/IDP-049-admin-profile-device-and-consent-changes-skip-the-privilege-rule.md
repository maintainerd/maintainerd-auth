# IDP-049: Admin changes to a user's profiles, trusted devices and consents skip the privilege rule, and gRPC SetDefaultUserProfile changes nothing

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Bug |
| Severity | Medium |
| Confidence | Confirmed (test against a real database) |
| Mode | Both |
| Component | `internal/user/handler_{profile,user_consent,user_trusted_device,profile_grpc}.go` |

## Summary
- IDP-005 refuses an admin change to a user the admin may not manage (the tenant owner, or anyone holding an elevated permission the admin lacks). Creating, updating and deleting a user's profile, revoking a trusted device and withdrawing a consent checked only the tenant, so a helpdesk role with `user:update` could change the owner's.
- gRPC `SetDefaultUserProfile` read the profile and answered success; the default never moved. Every profile the gRPC surface returned also said `is_default: true`.

## Acceptance criteria
- [x] Those changes answer 403 (gRPC `PermissionDenied`) for a user the admin may not manage, and write nothing.
- [x] `SetDefaultUserProfile` moves the default, and `is_default` is the row's own value.
- [x] A service principal acting alone is still held to its own policy, as before.

## Fix 2026-12-26
- `user.AdminTargets` (`FindInTenant` for reads, `FindManageable` for changes) is the one lookup of these admin routes; the handlers hold it instead of a repository (ARC-009).
- The gRPC profile changes apply the same rule to a delegated user.
- Setting a default profile now writes an audit row (`profile.set_default`, `profile.admin_set_default`).

**Tests:** `TestAdminChanges_RefuseAMorePrivilegedUser`, `TestUserProfileGRPC_ChangesHoldTheUserToTheSameRule`, and `TestAdminChanges_ProfilesHoldThePrivilegeRule` on a real database.
