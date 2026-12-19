# IAM-039: A whitespace-only policy version passes validation and the API answers 500

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-27.1) |
| Mode | Both |
| Component | `internal/iam/validation_policy.go:136,158` (`Version` is `Required` + `Length(1,20)`), `internal/platform/database/migration/008_create_policies_table.go` (`CHECK (btrim(version) <> '')`) |
| Standard | Invalid input answers 400 with a reason, never a 500 (docs/qa/README.md case G) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
`version: "   "` satisfies `Required` (a non-empty string) and `Length(1,20)`, then the table's `CHECK (btrim(version) <> '')` rejects the insert. The API answers `500 Failed to update policy` (and the equivalent on create). The console works around it (`policySchema` has a `\S` rule), so only API clients hit it.

## Evidence
- Case C-POL-27.1: POST and PUT with `version: "   "` → 500.

## Impact / failure scenario
A client error is reported as a server failure, alerting on 5xx and hiding the real cause from API users.

## Recommended fix
Trim before validating (`validation.Required` on `strings.TrimSpace`) or add a `Match(\S)` rule, answering 400 "Version is required".

## Acceptance criteria
- [ ] A whitespace-only version answers 400 on create and update.
- [ ] Case C-POL-27.1 passes without `knownBug`.

## Tests to add
- Go: `validation_policy_test.go` for a blank version. Remove the `knownBug('IAM-039', …)` line from C-POL-27.1 in `web/e2e/tests/console/policies/statements.spec.ts`.
