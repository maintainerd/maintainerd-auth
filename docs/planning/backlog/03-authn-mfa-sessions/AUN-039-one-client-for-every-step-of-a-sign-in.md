# AUN-039: The second factor was refused for people who had come from an app before

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/identity |

## Problem

Someone signs in from an app, and later opens the login page directly in the same tab. The password step named the remembered app; the second-factor step named the default client of the login page. The server binds the challenge to one client and refused the rest with "Authentication failed", for every method. The person could not get in from that tab.

The sign-up form had the same split: it was drawn for the remembered app and sent for the default client.

## Fix

`appendPublicAuthContext` uses the remembered client whenever a caller names none, so every step of one sign-in names the same client. Signed links (invitation, password reset) go back with exactly what they carry, through `appendSignedLinkContext`.

The check on the server was right and stays.

## Tests

`clientContext.test.ts`; by hand case MFA-11 in `tools/final/f03.mjs`.
