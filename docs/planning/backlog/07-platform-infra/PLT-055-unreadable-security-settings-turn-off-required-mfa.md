# PLT-055: When a tenant's security settings cannot be read, required MFA is not required

| Field | Value |
|---|---|
| Status | ⬜ Todo (needs the owner's decision: the fallback is documented as deliberate) |
| Type | Security · Reliability |
| Severity | High |
| Confidence | Confirmed (test against a real database) |
| Mode | Both |
| Component | `internal/secpolicy/{mfa,registration,password}_policy.go`, `internal/mfa/service_mfa.go` (`GetMFAPolicy`), about 45 call sites |

## Summary
The policy loaders answer a failed read of `security_settings` with the shipped defaults. The defaults are weaker than what a strict tenant configured:
- **MFA:** `mode=enforced` becomes `optional`. A user with no second factor signs in with a password alone.
- **Registration:** a tenant closed to sign-up, or limited to some email domains, is open (the client's own `allow_registration` still holds).
- **Password:** a new password is checked against the default rules.

## Evidence
Tenant with `mode=enforced` and no grace period, user with no factor. Sign-in is refused with 401. With `security_settings` renamed, the same request answers **200 with an access token** (acr 1).

It needs the settings query to fail while the user, client and session queries work: a statement timeout, a lock on that table, a broken replica. When the whole database is down nobody signs in either way.

## Why it is not simply fixed
`docs/features/multi-factor-auth.md` records it as a choice: a lookup failure "downgrades to `mode=optional` so a settings outage never locks users out". TST-024 lists it for the owner.

## Options
1. **Refuse (recommended).** The loaders return the error and the request is a 5xx until the settings can be read. The same function already refuses when the user's enrolled factors cannot be read, and the settings live in the same database as the users, so little availability is lost.
2. **Last known policy.** Keep each tenant's last policy in memory and use it. Sign-in keeps working, but a fresh process still has to refuse or downgrade, and a stale policy can be enforced.
3. **Keep it.** Accept the risk and say so in the security documentation.

## Acceptance criteria (option 1)
- [ ] With the settings unreadable, sign-in to a tenant that requires MFA, sign-up, and setting a password are refused with a 5xx.
- [ ] `docs/features/multi-factor-auth.md` describes the new behaviour.

## Related
TST-024, DAT-016, PLT-054
