# IDP-051: Your own email address is refused as a username

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reported by the owner on the live demo) |
| Mode | Both |
| Component | `internal/platform/valid/username.go`, `internal/authn/service_login.go`, `internal/user` |

## Summary
IDP-013 banned `@` from every username, because sign-in looked a name up as a username before it looked it up as an email: whoever took `alice@corp.com` as a username captured Alice's sign-in. The ban also refuses the ordinary case, a person who uses their own email as their username.

Keycloak had the same bug (GHSA-4vc8-pg5c-vg4x) and still allows email usernames; Auth0 has a setting for them.

## Acceptance criteria
- [x] An account can use its own email as its username, on every path that sets one.
- [x] Nobody can use somebody else's email, also when the account has no email. The database refuses it too.
- [x] An identifier with an `@` signs in the owner of that email.
- [x] A username that is the account's email follows a change of the email.
- [x] Sign-up with a registered address as both username and email does not tell that the address is registered (AUN-027).

## Fix 2026-12-26
- `valid.Username(username, email)` is the one rule: letters, digits and `. _ - + ! # $ ^ ~`, or the account's own email. `valid.UsernameLength` keeps 3 to 50 characters for a name and lets an email be as long as an email may be.
- Sign-in looks for the email first when the identifier has an `@`.
- Migration 083 replaces `chk_users_username_no_at` with `chk_users_username_own_email`.
- Tests: `TestEmailAsUsername` (real database), `TestUsername_EmailMustBeOwn`, `TestUsernameLength`.
