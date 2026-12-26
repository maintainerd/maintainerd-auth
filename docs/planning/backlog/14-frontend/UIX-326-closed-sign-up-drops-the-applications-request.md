# UIX-326: A sign-up link to an app whose sign-up is closed loses the app's request

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (production-mode server behind nginx, K4 smoke test) |
| Mode | Both |
| Component | `web/identity/src/utils/postAuthRoute.ts` |

## Summary
`/oauth/authorize?screen_hint=signup` opens the sign-up page. When sign-up is closed for the client, the page sent the user to a bare `/login`: the `client_id` and `request_id` were gone, so after signing in the user never returned to the application.

## Acceptance criteria
- [x] The user lands on the sign-in page with the application's request, and returns to the application after signing in.
- [x] `screen_hint` is dropped, so the two pages do not send the user back and forth.

## Fix 2026-12-26
- The guard keeps the query. Test: `postAuthRoute.test.ts`. Run end to end behind nginx: sign-in, consent, code exchanged for tokens.
