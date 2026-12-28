# UIX-354: A sign-in that hits a limit brings the empty form back without a word

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/identity/src/hooks/useAuth.ts` |

## Summary
After the password and the second factor the app reads the account. When that read failed, because of a rate limit or an outage, it counted as "no session" and the person saw the sign-in form again. The same reading elsewhere signed people out in the app after a passing outage.

## Acceptance criteria
- [x] The form shows the reason.
- [x] A failed read keeps the known account; only the server's "no session" clears it.
