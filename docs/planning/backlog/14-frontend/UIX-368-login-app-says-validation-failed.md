# UIX-368: The login app says "Validation failed" without a reason

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/identity/src/services/api/client.ts`, `web/platform/src/form/fieldWords.ts`, `web/identity/src/lib/validations/authSchema.ts` |

## Summary
Bad input on every form of the login app showed three gaps:

- when the server refused a field, the message under it was "Validation failed" (seen on the email code page of two-step verification);
- a user name of spaces was sent and only the password was reported;
- the phone page kept its button on for spaces, and pressing it did nothing.

## Fix
The server's field details become sentences: "Email must be a valid email address". The user name is trimmed before it is checked and sent. The button needs a number.

## Proof
`fieldWords.test.ts`; 14 forms with 6 kinds of bad input each (`tools/scripts/idf.mjs`).
