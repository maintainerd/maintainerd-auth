# UIX-260: The setup forms accept values the server refuses: tenant names of 2 and 64-100 characters, hyphen edges and reserved names; emails over 100; passwords over 100

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-SET-05; server side pinned by C-SET-44, C-SET-47 and C-SET-48) |
| Mode | Both |
| Component | `web/console/src/lib/validations/setupSchema.ts:21-58` against `internal/setup/validation_setup.go:74-151` |
| Standard | The form and the server agree on a limit (docs/qa/README.md case D) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The tenant step allows a name of 2 to 100 characters matching `^[a-z0-9-]+$`; the server needs 3 to 63, DNS-safe edges and a non-reserved name. The admin step allows an email up to 255 and a password up to 128; the server stops at 100 for both. The first mismatch a person meets is a server toast, in the middle of first-run setup.

## Evidence
- Case C-SET-05: `ab`, `-abc`, `abc-`, 64 characters, `admin` and `console` show no error on the tenant name field.
- Cases C-SET-44 and C-SET-47 show the server refusing them with 400 (and C-SET-46 and C-SET-48 the accepted side of each limit).

## Impact / failure scenario
A first-run operator picks the tenant name `admin`, gets a server error, and has no hint of the rule beforehand.

## Recommended fix
Align `setupSchema.ts` with the server (3 to 63, the anchored slug pattern, the reserved list shared with `tenantSchema.ts`, email 100, password 100).

## Acceptance criteria
- [ ] The form refuses what the server refuses, with the same numbers.
- [ ] Case C-SET-05 passes without `knownBug`.

## Tests to add
- Console: `setupSchema` tests at each limit. Remove the `knownBug('UIX-260', …)` line from C-SET-05 in `web/e2e/tests/console/setup/wizard.spec.ts`.

## Fix
`setupSchema` now uses the server's numbers: tenant name 3 to 63, the anchored DNS slug (own message for hyphen edges), the reserved list shared with `tenantSchema.ts`, email 100 and password 100. Vitest: `setupSchema.test.ts`; C-SET-04, C-SET-05 and C-SET-24 are updated to the same limits and the marker is removed.
