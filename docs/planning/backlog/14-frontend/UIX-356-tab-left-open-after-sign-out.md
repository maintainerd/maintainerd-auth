# UIX-356: A tab left open after signing out keeps showing the account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | identity app: `app/boot.ts`, `lib/queryClient.ts`, account pages |

## Summary
Sign out in one tab, and another tab went on showing the name, the email and the menu of the person who had left. The same after "Sign out everywhere" on another device. Its lists said "No active sessions found" and "No trusted devices", which was not true: the requests had been refused.

The lists said the same after any other failure, such as an outage. The preferences form opened empty, ready to overwrite what had not been read, and every second factor looked switched off.

## Acceptance criteria
- [x] A request refused for want of a session asks the server once whether there still is one. If not, the tab goes to the sign-in page and drops all data of the person.
- [x] The same when the tab comes back into view.
- [x] Somebody else who signed in meanwhile does not see data of the first person.
- [x] A wrong current password, or an outage, does not sign anybody out.
- [x] A page that could not load says so and offers "Try again".
- [x] Somebody who never saved preferences gets the empty form, as before.
