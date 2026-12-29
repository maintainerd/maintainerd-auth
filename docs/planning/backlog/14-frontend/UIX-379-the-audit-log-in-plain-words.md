# UIX-379: The audit log and the sign-in logs read as sentences

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

An entry read `client.set_status` with an id. One had to know the API to understand it.

## Change

Each entry says who did what to which thing. A panel beside the list shows the entry without leaving it. The technical record is still there, below.

## Tests

`web/console/src/pages/audit-log/components/AuditLogListing.test.tsx`, `web/e2e/tests/console/audit-logs`.
