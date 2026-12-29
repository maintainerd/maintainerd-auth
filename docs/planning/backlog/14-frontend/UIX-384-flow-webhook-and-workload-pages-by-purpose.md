# UIX-384: Registration flows, webhooks and workload identities show how they work

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

One had to read every setting to know what a new person goes through, whether a webhook arrives, or which outside token is let in.

## Change

- A registration flow shows its steps in order.
- A webhook starts with whether its last deliveries arrived.
- A workload identity shows the way of a token: who issues it, on what conditions, and what it may act as.

## Tests

`web/console/src/pages/{registration-flows,webhooks,workload-identity}/details/*.test.tsx` and their folders in `web/e2e/tests/console`.
