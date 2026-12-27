# UIX-347: The account pages break on a phone, Enter does nothing in some forms, and the phone page cannot be found

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability / Accessibility |
| Severity | Medium |
| Confidence | Confirmed (47 pages of the identity app looked at in 390, 820 and 1280 pixels, 2026-12-28) |
| Mode | Both |
| Component | `AccountLayout`, `SettingsActionRow`, `SettingsCard`, MFA setup pages, `VerifyPhonePage`, console `StepUpDialog` and `DeleteConfirmationDialog` |

## Summary
- On a phone the sign-out button had no name, six of nine menu entries were hidden with no sign of the open one, text beside buttons was one word wide, "Cancel" left the card, and the data page was wider than the screen.
- Pressing Enter did nothing when adding a second factor or a phone number, in the console's "Confirm it's you" dialog, when typing a name to delete something, and when inviting a member.
- No page linked to the phone number page. A verified number could not be changed, and a wrong one could not be corrected after "Send code".
- The security page did not show the username.
- After signing out the page said "Signing out. Completing the logout request." for ever.

## Acceptance criteria
- [x] No page is wider than the screen at 390 and 820 pixels, every button has a name, the open menu entry is in sight.
- [x] Enter sends each of these forms once.
- [x] The security page links to the phone number, which can be added, corrected and changed, and shows the username.
- [x] The sign-out page says that you are signed out.
