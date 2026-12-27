# AUN-035: An administrator can remove the tenant owner's second factor

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `POST /mfa/admin/users/{id}/reset`, `.../reset/{method}` |

## Summary
Every other change to somebody's account follows one rule (IDP-005, IDP-049): the owner's account is the owner's, and nobody changes an account that holds more than their own. The two MFA resets did not ask. Anybody with `user:mfa:reset`, a support role for example, could strip the second factor of the owner or of a super-admin. It did not open the account, the password was still needed, and the user was told by email.

## Acceptance criteria
- [x] Both resets answer 403 for the owner and for an account with more rights than the caller's.
- [x] Every other write under `/users/{id}` was tried against the owner by hand: refused, except unlocking, which is harmless.
- [x] The operator runbook says how an owner who lost the second factor gets back in.
