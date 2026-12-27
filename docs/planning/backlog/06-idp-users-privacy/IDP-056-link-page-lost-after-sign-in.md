# IDP-056: Signing in to confirm an account link ends on the account page, and nothing is linked

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | identity app: `utils/postAuthRoute.ts` |

## Summary
Somebody signs in with a provider, and the address already has an account here. The page asks to sign in to that account to link the two. After the sign-in the person landed on the account page instead of the confirmation, so the accounts were never linked, and the provider led to the same page the next time. The code that finishes a sign-in did return there, but the route guard, which reacts to the same event, was faster and did not know the page.

## Acceptance criteria
- [x] The guard and the end of the sign-in agree: back to the link page, also while an app waits for the sign-in.
- [x] After the confirmation, signing in with the provider goes straight in.
