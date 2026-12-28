# UIX-362: A new primary colour left the buttons in the old one; themes accepted text that is not a colour

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console/src/pages/branding, internal/branding |

## What happened
- Changing **Primary** in a theme changed links and icons, but the sign-in button, the primary buttons and switches stayed blue: each stores its own copy of the colour.
- The theme's "Create button" settings had no effect: the menu trigger replaced the name its style rule looks for.
- A colour such as `#zzz` or `red;}body{…}` was saved without a word. Browsers drop it, so nothing breaks, but the setting does nothing.
- After the active theme was deleted, no theme was marked active.

## Fix
Primary takes along the settings that repeat it, with a darker hover; one that was given its own colour stays. Wrong colours are marked on the setting and named in the message. The Create button follows its settings. Deleting the active theme makes the built-in one active, with its own audit entry.

## Proof
`themeTokens.test.ts`, `TestBrandingService_DeleteActiveHandsOver`; by hand on the console and the sign-in page.
