# UIX-353: Menus and buttons keep the rights of a role that is gone

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test of an ownership transfer, 2026-12-28) |
| Mode | Both |
| Component | `web/console` session |

## Summary
The console reads the caller's permissions once. An owner who transferred the tenant kept every menu, and read "You are not a member of this tenant" and "Insufficient permissions" beside the success message. The same happened to anybody whose role another admin changed. The server refused everything, so this was only confusing.

## Acceptance criteria
- [x] After a 403 the account is read again, once for a burst, and menus and pages follow.
- [x] A transfer ends with one message and the "You don't have access" page.
- [x] A failed read never signs anybody out.
