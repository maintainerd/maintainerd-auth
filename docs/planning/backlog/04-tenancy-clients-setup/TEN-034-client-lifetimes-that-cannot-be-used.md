# TEN-034: A client's token lifetime that cannot be used is dropped or crashes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/client/validation_client_lifetimes.go`, `internal/platform/apperror/classify.go`, `web/console/src/lib/validations/clientSchema.ts` |

## Summary
`access_token_lifetime`, `refresh_token_lifetime`, `session_idle_timeout` and `session_absolute_timeout` of a client were not checked by the server:

- -5, 1.5 or "x" answered 200 and the setting was cleared, so the administrator believed in a limit that was never set;
- 99999999999, or a refresh token shorter than its access token, answered 500.

`daily_send_limit` of the SMS settings and `display_order` of a connection crashed on a large number in the same way.

## Fix
Whole seconds from 1 to 30 days for the access token (Auth0's limit: it cannot be taken back everywhere) and to one year for the others, which is what a tenant may set for all its clients. The longer one of a pair may not be the shorter. The console checks the same. A number that a column cannot hold is the caller's mistake (400) wherever it slips through.

## Proof
`TestValidateClientConfig_Lifetimes`, `TestClassify_RefusedValues`; by hand with 11 values (`tools/scripts/big.mjs`).
