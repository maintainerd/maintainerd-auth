# IDP-053: An expired invitation is listed as pending

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/invite`, invitations page |

## Summary
Until a clean-up ran, an overdue invitation read "Pending" with a date in the past. Once marked as expired, the console offered no way to send it again, although the API allows it. The page of an unusable link ran two sentences together ("Invite has expired Ask whoever invited you").

## Acceptance criteria
- [x] Overdue invitations read "Expired" at once.
- [x] "Resend Invitation" is offered for them.
- [x] The two sentences have a full stop between them.
