# IAM-048: A policy resource with a space is accepted and can never match

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/iam, web/console/src/pages/policies |

## What happened
An action with a space was refused, a resource like `x y` was saved. It can never match a request, so the rule silently does nothing. The form also marked Description as required although it is not.

## Fix
Resources follow the same rule as actions, and Description has no star.

## Proof
`TestPolicyStatement_ResourceWithoutSpaces`; by hand.
