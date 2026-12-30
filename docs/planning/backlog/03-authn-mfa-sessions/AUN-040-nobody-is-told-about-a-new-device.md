# AUN-040: Nobody is told about a new device

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (code read and sign-in by hand, 2026-12-30) |
| Mode | Both |
| Component | internal/authn, internal/platform/security, web/console |

## Problem

- "New Device Notification" says that it alerts users when a login occurs from a new device. It only wrote an entry to the sign-in log.
- A sign-in with a second factor, by an emailed link or after a forced password change was not looked at.
- A device was the address plus the exact browser version, so a phone was a new device every day.

## Change

- The account holder gets the security email (`user:security:notice`) with the browser, the system and the address. Only a verified address gets it, and not for the first device of an account.
- The check runs where the login service creates a session, so every one of its ways to sign in counts, after the second factor. SMS sign-in does the same.
- A device is a browser on a system, without version and address (`threatDeviceFingerprint`). Another address within 15 minutes is still reported as "different location".
- The text of the switch says what happens.

Not covered: a sign-in through another identity provider without our second factor. That provider does it.

## Tests

`TestRecordLoginThreatSuccess_TellsTheHolderAboutANewDevice`, `TestDeviceName`, `TestRecordLoginThreatSuccess_ReportsSignals`; NDV-01 to NDV-04 by hand.
