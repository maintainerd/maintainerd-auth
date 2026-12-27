# AUN-038: Somebody with a passkey or text messages cannot get backup codes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | identity app: second-factor pages |

## Summary
Backup codes were shown, counted and renewed only on the page of the authenticator app, and only while it was set up. Somebody whose second factor is a passkey or text messages, and who loses it, had no way back in without an administrator. The server always allowed it. GitHub offers recovery codes whatever the second factor is.

## Acceptance criteria
- [x] With any second factor, Two-Factor Auth lists backup codes; without one it does not.
- [x] They have a page of their own, with the same confirmation, hidden display, copy and download.
