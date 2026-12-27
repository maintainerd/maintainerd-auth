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

## Acceptance criteria
- [x] A display name has 2 to 200 characters.
- [x] The two switches are gone, and the form says where rotation is set.
