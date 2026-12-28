# IAM-047: An administrator cannot put a role of the own tenant into a registration flow or an invitation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/idp/service_registration_flow.go`, `internal/invite`, `internal/user/service_user_role.go` |

## Summary
A registration flow, and an invitation through one, could only hand out roles that its author holds. A super-administrator creates the role `editor` for the editors and does not hold it, so "you cannot grant roles you do not possess" answered every attempt. Assigning the same role to a user directly worked.

The client list of the form also offered machine-to-machine clients, which have no sign-up page.

## Acceptance criteria
- [x] One rule for all three ways: somebody may hand out a role that they hold, or that they could assign to a user directly (`user:update` and every elevated permission of the role).
- [x] A role with administrative permissions still cannot be part of a flow, and a system role neither.
- [x] A flow for a machine client is refused, and only active apps with a sign-up page are offered.
