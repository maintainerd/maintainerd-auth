# UIX-293: The security forms do not check the cross-field and upper-limit rules the server enforces

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-SEC-151, C-SEC-152, C-SEC-153, C-SEC-158 and C-SEC-162) |
| Mode | Both |
| Component | `web/console/src/lib/validations/{mfaConfigSchema,sessionSettingsSchema,lockoutConfigSchema,registrationConfigSchema,threatDetectionSettingsSchema}.ts` against `internal/secpolicy/validation_setting.go:206-442` |
| Standard | The form refuses what the server will refuse (docs/qa/README.md case C) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The server rejects a set of values that the forms accept: Trusted Device above 365 days, Enrollment Grace and Admin Grace above 90, Recovery Codes between 1 and 7, a Max Lockout Duration shorter than the Lockout Duration, a Step-Up Threshold above the Block Threshold, SameSite=None without Secure cookies, and Auto-Confirm together with Require Email Verification. The person submits and learns of it from a toast.

## Evidence
- Cases C-SEC-151, C-SEC-152, C-SEC-153, C-SEC-158 and C-SEC-162: each mistake is made on the form, Save Changes sends one PUT, the server answers 400 (cases C-SEC-101 to C-SEC-119 show the 400 for the crafted request; the password form already checks min ≤ max, C-SEC-167).
- Case C-SEC-130: the 400 reaches the person as a toast; C-SEC-131 shows no field is marked (the class of UIX-224).

## Impact / failure scenario
A 400 after every attempt on a form whose limits are in the help text ("0 or 8–16", "1–60") and the field it concerns stays unmarked.

## Recommended fix
Add the missing `.max()` and `.test()` rules to the schemas (they are listed in the server file), and run the server's 400 `details` through `applyServerErrors` so the named field is marked.

## Acceptance criteria
- [ ] Each mistake above is refused on the form before any request, on the field it concerns.
- [ ] Cases C-SEC-151, C-SEC-152, C-SEC-153, C-SEC-158 and C-SEC-162 pass without `knownBug`.

## Tests to add
- Console: schema tests per setting (each limit and each cross-field rule).
- Remove the `knownBug('UIX-288', …)` and `knownBug('UIX-224', …)` lines from `web/e2e/tests/console/security/rules.spec.ts`.
