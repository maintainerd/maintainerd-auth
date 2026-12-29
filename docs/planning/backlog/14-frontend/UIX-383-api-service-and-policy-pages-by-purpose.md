# UIX-383: The pages of an API, a service and a policy show what they are for

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

They were three times the same page with other fields.

## Change

- An API shows the value apps ask for and its permissions, grouped by what they are about.
- A service shows its APIs and who may act as it.
- A policy shows each rule as a sentence, with the JSON below.

## Tests

`web/console/src/pages/{apis,services,policies}/details/*.test.tsx` and their folders in `web/e2e/tests/console`.
