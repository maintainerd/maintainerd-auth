# PLT-055: When a tenant's security settings cannot be read, required MFA is not required

| Field | Value |
|---|---|
| Status | ✅ Done |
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
- [x] With the settings unreadable, sign-in to a tenant that requires MFA, sign-up, and setting a password are refused with a 5xx.
- [x] `docs/features/multi-factor-auth.md` describes the new behaviour.

## Related
TST-024, DAT-016, PLT-054

## Decision 2026-12-26 (owner: "go with the recommended one and the common practice")
Option 1. Other identity servers treat this as a vulnerability, not as a trade-off:
- **authentik** published [GHSA-jw8g-8f5p-9pwm](https://docs.goauthentik.io/security/cves/GHSA-jw8g-8f5p-9pwm/): a policy error, such as a full database disk, skipped a login stage, MFA included. Fixed in 2026.5.9 and 2026.8.7. Its policy bindings also default to "fail" when a policy errors.
- **Ory Kratos** published [CVE-2024-45042](https://osv.dev/vulnerability/CVE-2024-45042) for a session accepted at a lower assurance level than required.
- **OWASP Top 10:2025 A10** lists CWE-636, "Not Failing Securely".

## Fix 2026-12-26
- `LoadMFAPolicy`, `LoadRegistrationPolicy` and `LoadPasswordPolicy` return an error, so the compiler makes every caller decide.
- `/oauth/authorize`, pushed requests and the social sign-in read the settings before they decide whether MFA and PKCE are required (`withReadableSettings`).
- The MFA service also ignored a failure to find the user's tenant and then used tenant 0, which has no policy.
- Unchanged: the lockout policy falls back to defaults that keep lockout on. Token lifetimes, the threat checks and the 5-minute step-up window fall back too.

**Behaviour:** while the settings of a tenant cannot be read, sign-in, sign-up, password changes and MFA changes answer a 5xx. Signed-in users keep their session.

**Tests:** `TestOutage_KeepsTheTenantPolicy` (integration: sign-in, `/oauth/authorize`, sign-up), `TestLoadPolicies_FailedReadIsAnError`. Three unit tests had the fallback written down and were corrected.
