# PLT-062: Some times are hours off when the server does not run in UTC

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test on a server in UTC+8, 2026-12-27) |
| Mode | Both |
| Component | trusted devices, consents and connected apps responses |

## Summary
Six fields wrote the server's local time with a "Z" behind it. "Last used" of a trusted device was eight hours in the future. The published image runs in UTC and is not affected.

## Acceptance criteria
- [x] The times are converted to UTC before they are written.
