# UIX-339: The client form refuses short names and has two switches that do nothing

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `ClientAddOrUpdateForm`, `internal/client` |

## Summary
A display name needed eight characters, so "Slack" was refused. "Refresh Token Rotation" and "Multi-Resource Refresh Token" were saved and never read: rotation is a tenant setting.

The MFA settings had the same method twice: a checkbox "SMS" and a switch "Allow SMS" further down. The switch alone changed nothing. A new tenant's authenticator issuer could show "Lula", an old product name.

## Acceptance criteria
- [x] A display name has 2 to 200 characters.
- [x] The two switches are gone, and the form says where rotation is set.
- [x] An MFA method has one control, and no old product name is left.
