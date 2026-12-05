# PLT-003: SMS send cost/abuse controls are inert: the per-phone send throttle is never recorded and the daily SMS budget reads a non-existent tenant 0

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_sms_login.go`, `internal/platform/security/security.go`, `internal/server/router.go`, `internal/platform/database/migration/005_create_sms_config_table.go` |
| Standard | OWASP ASVS V11.1.4 (anti-automation), OWASP Automated Threats OAT-009/SMS pumping; CWE-770, CWE-799 |

## Summary
Unauthenticated `POST` SMS-OTP send has two intended cost controls, and neither works. The per-phone throttle only **reads** a counter that nothing ever writes. The "daily SMS send budget" queries `sms_config` for `tenant_id = 0`, which cannot exist, gets 0, and treats 0 as "no limit". The tenant-configurable `daily_send_limit` (default 1000) is enforced nowhere. The route also sits outside the 10 req/min credential limiter, so the only remaining ceiling is the 100 req/min per-IP-per-path limiter.

## Evidence
`internal/authn/service_sms_login.go:102`: throttle check:
```go
if err := security.CheckRateLimit("sms-otp:send:" + phone); err != nil {
```
`internal/platform/security/security.go:409-463`: `CheckRateLimit` only `GET`s `rl:count:<id>`/`rl:lock:<id>`. Only `RecordFailedAttempt` (`:466`) increments it. `grep -rn RecordFailed internal` finds callers only in `internal/mfa` and `internal/user`, none for `sms-otp:send:` or `sms-otp:verify:`. The MFA package documents this exact trap at `internal/mfa/service_mfa.go:63-70` and fixed it there with `checkAndRecordOTPSend`.

`internal/authn/service_sms_login.go:141` and `:346-358`:
```go
if err := security.CheckAndRecordSMSDailyBudget(ctx, "global", smsDailySendLimit(s.db, 0)); err != nil {
...
Where("tenant_id = ? AND status = 'active' AND deleted_at IS NULL", tenantID).
    Scan(&limit).Error; err != nil || limit == 0 {
    return 0
```
`security.go:648-651`: `if limit <= 0 { return nil }`. `sms_config.tenant_id` has an FK to `tenants(tenant_id)` (migration 005, line ~39), and BIGSERIAL never yields 0. This is the **only** call site of `CheckAndRecordSMSDailyBudget`, so MFA and phone-verification SMS sends have no budget at all.

`internal/server/router.go:303-308`: the SMS login group has IP restriction, maintenance and status gates, but not `authRateLimit` (compare `:246-247`).

Tests mask the bug: `service_sms_login_test.go:92-97,146` stub `smsDailySendLimit` and ignore `tenantID`, and `:516` pre-seeds the lock key instead of driving the counter.

Secondary: when Redis errors, `CheckAndRecordSMSDailyBudget` falls back to a process-local map `smsBudgetCounters` (`security.go:670-675`). That map is never pruned (one key per day per scope) and the budget becomes per replica.

## Impact / failure scenario
An attacker who knows, or registers, a phone number on an active user in a tenant can call send-OTP in a loop. That allows 100/min per IP per path, multiplied by any number of IPs or IPv6 addresses (see PLT-011). The results are SMS bombing of the victim and unbounded Twilio/SNS/Vonage spend on the tenant's or system's account (the system tenant's SMS config is the fallback, `internal/platform/sms/factory.go:30-39`). If self-registration accepts a `phone` (`internal/authn/validation_register.go:46`), attacker-owned premium-rate numbers can be attached, which is classic SMS toll fraud.

## Root cause
`security.CheckRateLimit` is a read-only gate whose contract ("caller must also record") is easy to miss. The budget helper is called with a placeholder tenant ID instead of the resolved client tenant.

## Recommended fix
- Record the send before delivery, as MFA does (`checkAndRecordOTPSend`): key per recipient and per IP, and for verify record a failure on each mismatch.
- Call `CheckAndRecordSMSDailyBudget(ctx, fmt.Sprint(tenantIDVal), smsDailySendLimit(s.db, tenantIDVal))` after the client is resolved. Apply it in every SMS send path (MFA step-up/enrolment, phone verification). Add a global ceiling as well.
- Mount `authRateLimit` on the SMS login group.
- Consider making `CheckRateLimit` record-and-check (atomic INCR) to remove the footgun (see PLT-010).
- Bound or replace the in-memory fallback map (fail closed for SMS when Redis is down).

## Acceptance criteria
- [ ] N+1 sends to the same phone within the window return 429 in a test against real (mini)Redis, without pre-seeded keys.
- [ ] A tenant `daily_send_limit` of 5 blocks the 6th SMS of the day for that tenant, across SMS login, MFA and phone verification.
- [ ] The SMS login group carries the credential-endpoint per-IP limit.

## Tests to add
- miniredis-backed service test for `SendOTP` that drives the counter through real calls.
- Test that `smsDailySendLimit` is invoked with the resolved tenant ID (assert the argument instead of ignoring it).

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [AUN-004](../03-authn-mfa-sessions/AUN-004-sms-daily-budget-always-unlimited.md)
- PLT-010 (same read-only-gate misuse on email/identifier paths), PLT-011 (per-path/IPv6 limiter keying), PLT-006 (`log` SMS provider).
- 03-authn-mfa-sessions (SMS login flow ownership).

## Fix 2026-11-28
- Per-phone send throttle: `SendOTP` now records each send (`RecordFailedAttempt("sms-otp:send:"+phone)`) right after the read-only check and before the user lookup, so it also cannot reveal which numbers exist. 5 sends per 15 min, then a 30 min lock (the shared limiter constants, same pattern as MFA's `checkAndRecordOTPSend`). `VerifyOTP` records a failure on each code mismatch, feeding the `sms-otp:verify:` gate.
- Daily budget moved to the shared place every SMS path uses: `sms.NewProviderFromDB` now reads `tenant_id` and `daily_send_limit` of the `sms_config` row it uses and wraps the provider so each `Send` calls `CheckAndRecordSMSDailyBudget("tenant:<config tenant>", limit)`. SMS login, MFA step-up/enrolment and phone verification are all covered. A tenant without its own config uses the system config and its budget (whoever pays). The broken `smsDailySendLimit(db, 0)` call and helper are removed.
- Behaviour change: when the budget is exhausted on SMS login the OTP is stored but not delivered and the response stays generic (it used to return 400 "SMS send budget exceeded"). MFA/phone paths get the send error they already handle.
- `authRateLimit` (10 req/min per IP) is mounted on the SMS login route group.
- Tests: `TestNewProviderFromDB_EnforcesDailySendLimit` (sms; failed before), `TestSendOTP/per-phone_send_throttle_trips_after_repeated_sends` (miniredis, no pre-seeded keys; failed with the record line removed), `TestPublicSMSLogin_CredentialRateLimit` (server; failed without the limiter, 11th request was 400).
- Not done: a global cross-tenant ceiling, and failing closed / bounding the in-memory fallback map when Redis is down.

## Fix 2026-11-28 (second pass)
Commit `8348ffee`. The in-memory fallback of `CheckAndRecordSMSDailyBudget` (used when Redis is unset or erroring) now keeps only today's counters: on the first write of a new UTC day the map is replaced, so it is bounded by the number of scopes. Test `TestCheckAndRecordSMSDailyBudget_FallbackDropsOldDays` (did not build before: no day field).
Decision, not changed: failing closed for SMS when Redis errors would stop SMS login and MFA delivery for every tenant during a Redis blip. The per-replica fallback budget stays as the degraded mode (limit × replicas at worst).
Left: a global cross-tenant ceiling. It needs a configured default (a new env var), which is an owner call; with no default it would be inert.

## Fix 2026-11-28 (sweep)
Commit `c45f3d9b`. The global cross-tenant ceiling: `SMS_GLOBAL_DAILY_LIMIT` (`config.SMSGlobalDailyLimit`), default 10000 sends per UTC day, `0` disables. `budgetedProvider.Send` books each send against the paying config's `daily_send_limit` and then against the `global` scope of the same `CheckAndRecordSMSDailyBudget` counter (Redis across replicas; the bounded per-replica map when Redis is down). Default chosen in the spirit of Cognito/SNS account-level spend limits: high enough not to block a normal deployment, low enough to cap an abuse run; operators tune it. A send refused by the tenant budget is not counted globally; one refused globally has already used one unit of its tenant budget.
- Docs: env reference row.
- Test: `TestNewProviderFromDB_EnforcesGlobalDailyCeiling` (three tenants with no own limit, ceiling 2: the third send fails). Did not build before (no setting). sms package passes.
