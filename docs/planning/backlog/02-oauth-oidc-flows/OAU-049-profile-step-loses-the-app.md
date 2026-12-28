# OAU-049: Finishing the profile step after an app's request ends on the account page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `web/identity/src/utils/postAuthRoute.ts` |

## Summary
Somebody signed in at the login app but without a profile, sent there by an app in a new tab, completed the profile and landed on the account page. The app's request was forgotten.

## Acceptance criteria
- [x] The app's request is remembered before the detour and resumed after it.
