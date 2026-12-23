# PLT-048: Security settings with no maximum accept any number, however large

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-SEC-40, C-SEC-50, C-SEC-70 and C-SEC-80) |
| Mode | Both |
| Component | `internal/secpolicy/validation_setting.go:206-442` (`Min(1)` / `Min(0)` without `Max` for `progression_reset_hours`, `lockout_duration_minutes`, `observation_window_minutes`, `max_lockout_duration_minutes`, `idle_timeout_minutes`, `absolute_timeout_hours`, `max_concurrent_sessions`, `refresh_token_reuse_interval_seconds`, `registration_rate_limit_per_ip_per_hour`, `verification_token_ttl_hours`, `velocity_failures_per_ip_per_hour`, `distinct_accounts_per_ip_per_hour`) |
| Standard | A setting has a sane range |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The numeric fields listed have only a minimum. `PUT {"progression_reset_hours":2147483648}` is answered 200 and stored, and the forms have no maximum either.

## Evidence
- Cases C-SEC-40 (lockout), C-SEC-50 (sessions), C-SEC-70 (registration) and C-SEC-80 (threat): a crafted PUT of 2147483648 on the case's field answers 200. The password, MFA and token settings refuse it (C-SEC-20, C-SEC-30, C-SEC-60 pass): they have maximums.

## Impact / failure scenario
A fat-fingered value (an extra digit) turns a lockout of 30 minutes into one that lasts for centuries, or a session limit into no limit, without warning.

## Recommended fix
Give each field a documented maximum (e.g. lockout durations ≤ 525600 minutes, hours ≤ 8760, counts ≤ 10000) in the server rules and mirror it in the yup schemas.

## Acceptance criteria
- [ ] 2147483648 is answered 400 on every number field.
- [ ] The listed cases pass without `knownBug`.

## Tests to add
- Go: validation rows; console schemas.
- Remove the `knownBug('PLT-048', …)` line from `web/e2e/tests/console/security/settings.spec.ts`.
