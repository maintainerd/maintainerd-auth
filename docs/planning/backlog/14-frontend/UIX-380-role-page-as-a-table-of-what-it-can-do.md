# UIX-380: The page of a role shows what it can do

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

The permissions of a role were a long list of names.

## Change

A table of things and actions: one row for users, one for applications, and a tick for each action the role has. The list of names is one click away.

## Tests

`web/console/src/pages/roles/details/RoleDetailsPage.test.tsx`, `web/e2e/tests/console/roles`.
