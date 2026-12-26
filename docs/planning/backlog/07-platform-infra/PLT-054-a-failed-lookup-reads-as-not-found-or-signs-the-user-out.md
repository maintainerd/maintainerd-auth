# PLT-054: A failed database lookup reads as "not found" or "sign in again", so a short outage signs users out

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Reliability |
| Severity | High |
| Confidence | Confirmed (test against a real database with a table taken away) |
| Mode | Both |
| Component | `internal/authn/service_refresh.go`, `internal/oauth/service_token.go`, `internal/platform/middleware/jwt_middleware.go`, and 220 lookups in 11 domains |

## Summary
`if err != nil || x == nil { return NewNotFound(...) }` answered a failed lookup like an empty one. While the database (or one query) fails:
- **Users were signed out.** Refreshing the console or account pages turned a session that could not be read into 401 "session is no longer valid", and the handler then cleared the sign-in cookies. Its own comment says a 5xx keeps them "so a blip doesn't force a re-login"; it never got one. OAuth clients got `invalid_grant`, which tells them to drop the refresh token. A token whose revocation could not be read was a 401 too.
- **Records did not exist.** 187 lookups answered 404, so a caller that reconciles may create the record again. 30 answered 401 or 403.
- **Nothing was logged as an error**, because a 404 is not one.

## Acceptance criteria
- [x] A lookup that fails is a 5xx with the cause in the log; one that finds nothing keeps its answer.
- [x] While a session cannot be read, refresh is a 5xx that leaves the cookies (first party) or `server_error` (OAuth), and works again afterwards with the same refresh token.
- [x] A token whose revocation cannot be read is still refused, with 503 (gRPC `Unavailable`), not as an invalid token.
- [x] New code cannot bring the pattern back.

## Fix 2026-12-26
- `apperror.OnMiss(err, miss)` returns `miss` only when the lookup worked. An id that is not a UUID at all still counts as a miss.
- `jwt.ErrRevocationUnknown` separates "could not check" from "invalid".
- The consent and trusted-device handlers wrote a bare 500 and logged nothing; they use `HandleServiceError` now.
- A code lookup that fails no longer counts as a wrong MFA code.

**Tests:** `TestOutage_KeepsUsersSignedIn` (integration), `TestOnMiss`, `TestRefreshToken/an_outage_does_not_sign_the_user_out`, and the arch rule `TestFailedLookupIsNotAMiss`. 27 unit tests had the old answer written down and were corrected.
