# OAU-052: Tokens of a closed account are still vouched for, and can be traded for new ones

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test and `tests/e2e`, 2026-12-29) |
| Mode | Both |
| Component | `internal/oauth/token_subject.go`, `internal/oauth/service_token.go` (`introspectFor`), `internal/oauth/service_token_exchange.go`, `internal/user/service_user.go`, `internal/user/service_user_anonymize.go` |
| Standard | RFC 7662 §2.2, RFC 8693 §2.2.2, OpenID Connect Back-Channel Logout 1.0 |

## Summary
An administrator suspends, deactivates or deletes an account. Sessions and refresh tokens ended at once, and Maintainerd's own routes refused the access token. Five things around it were wrong:

1. **Introspection** (REST and gRPC) checked the person only for tokens with a browser session. An access token of a device code or CIBA sign-in, or exchanged from one, was `active` until it expired.
2. **Token exchange** checked the person only for a delegation. A confidential client could trade any access token of a closed account, or of a session that was signed out, for a new one. The new token never outlived the old one.
3. **A delegated token** names the user by UUID, but introspection looked for a sign-in identity with that id. Only a user made by an administrator has one, so for everybody who signed up themselves such a token was always inactive.
4. **Deleting an account** removed the identities before the apps were told, so back-channel logout found nobody to name and no app was told. Erasing an account had the same order.
5. **A code of a deleted account** answered 500 `server_error` at the token endpoint, not `invalid_grant`.

## Impact
At most the remaining life of an access token, 15 minutes by default, and only for an API that relies on introspection. An API that checks the signature alone cannot see a closed account in any case.

## Fix 2026-12-29
- `liveTokenSubject` answers who a token speaks for and whether they may still use it. Introspection and token exchange both ask it: active account, live session when there is one, and the user's UUID for a delegated token. A machine's token has no person and is not checked.
- When the answer cannot be read, both say `server_error`: an app drops its user on "inactive" and on `invalid_grant` (PLT-054). Introspection used to answer "inactive".
- An exchanged machine token is labelled `sub_type: client`, no longer `exchange`, so it is not taken for a person. It is not labelled `service`, which would admit it to gRPC.
- Apps are told before the identities are deleted. The code grant looks at the account before the identity.

## Behaviour to know
- A token exchange now also needs a live session, as the refresh grant does.
- A machine token that the previous version exchanged is reported inactive after the upgrade, until it expires (15 minutes at most).
- A user's token that is exchanged without an actor from a delegated one loses the `act` claim. With a browser session behind it, introspection reports it inactive for a user who signed up, as before.

## Tests
- `TestOffboarding`, `TestSignedOut_TokensAreNotTraded` (`tests/e2e`): suspended, deactivated, deleted; made by an administrator or signed up.
- `TestLiveTokenSubject`, `TestTokenSubject_OutageIsNotARefusal`, `TestTokenExchange_MachineSubjectStaysAMachine` (`internal/oauth`).
- C-USR-39 and C-USR-49 (Playwright), and OFF-01 to OFF-15 [by hand](../../../qa/reports/2026-12-29-offboarding/log.md). They fail on the code before the fix.
- Not tested on its own: that the apps are told when an active account is erased.
