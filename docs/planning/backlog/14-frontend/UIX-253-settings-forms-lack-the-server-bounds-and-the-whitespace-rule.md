# UIX-253: The settings forms accept values the server refuses: no upper bounds, and a whitespace-only maintenance message

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-TNS-16 and C-TNS-17) |
| Mode | Both |
| Component | `web/console/src/lib/validations/rateLimitConfigSchema.ts`, `auditConfigSchema.ts`, `maintenanceConfigSchema.ts` against `internal/tenant/validation_setting.go:20-140` |
| Standard | The form and the server agree on a limit (docs/qa/README.md case D) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The schemas only require a minimum of 1. The server refuses Requests per Window above 100000, Window Duration above 3600 and Retention above 3650, and a message that is only whitespace. The form sends them, the server answers 400 and the person sees the refusal as a toast, not on the field.

## Evidence
- Case C-TNS-16: 100001, 3601 and 3651 are sent (three PUTs) and refused; no field is marked.
- Case C-TNS-17: a message of five spaces passes "Message is required" and is refused by the server ("message cannot be empty").
- C-TNS-15 and C-TNS-26 show the server's limits and the toast.

## Impact / failure scenario
Low: the server holds the line; the person gets a late, field-less error.

## Recommended fix
Add `.max(100000)`, `.max(3600)`, `.max(3650)` and a trimmed `required` on the message to the three schemas, with catalog messages.

## Acceptance criteria
- [ ] Each out-of-range value and a blank message is refused on its field with no request.
- [ ] Cases C-TNS-16 and C-TNS-17 pass without `knownBug`.

## Tests to add
- Console: schema tests at the limits. Remove the `knownBug('UIX-253', …)` lines from C-TNS-16 and C-TNS-17 in `web/e2e/tests/console/tenant-settings/panels.spec.ts`.

## Fix
`rateLimitConfigSchema` now stops at 100000 requests and 3600 seconds, `auditConfigSchema` at 3650 days (`.max` with the catalog's "Cannot exceed" message, whole numbers only), and `maintenanceConfigSchema` refuses a message of only whitespace. Each refusal shows on its field with no request. Vitest: `settingsSchemas.test.ts` at each limit and `SettingsPanels.test.tsx`; the `knownBug` markers are removed from C-TNS-16 and C-TNS-17.
