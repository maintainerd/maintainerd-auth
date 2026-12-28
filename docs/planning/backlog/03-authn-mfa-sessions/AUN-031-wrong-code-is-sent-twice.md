# AUN-031: A wrong current password or code is sent twice by the login app

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `web/identity/src/services/api/client.ts`, `internal/platform/apperror` |

## Summary
The client refreshes the token and repeats a request that got a 401. A wrong current password and a wrong code are also 401, so each was sent, and counted, twice.

## Acceptance criteria
- [x] A 401 about the typed password or code carries `invalid_password` or `invalid_code`.
- [x] The client repeats only a request that failed because of the session.
