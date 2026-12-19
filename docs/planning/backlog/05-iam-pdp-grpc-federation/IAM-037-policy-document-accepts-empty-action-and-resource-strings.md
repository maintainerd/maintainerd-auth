# IAM-037: The server stores a policy statement whose action or resource is an empty string

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-24.04 and C-POL-24.05) |
| Mode | Both |
| Component | `internal/iam/validation_policy.go:70` (`validation.Each(validation.Match(policyActionPattern))`), `:71-72` (resources have no per-entry rule) |
| Standard | A write the client cannot produce is still refused at the trust boundary (IAM-010); the message promises "a non-empty name" |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
ozzo `Match` skips empty strings, and `Each` hands it each entry, so `action: [""]` passes the rule whose message reads "Statement action must be a non-empty name without spaces". `resource: [""]` has no per-entry rule at all. Both are saved (201) and update (200).

## Evidence
- Cases C-POL-24.04/05: `POST /policies` with `action: [""]` and with `resource: [""]` → 201, the document stored with the empty entry.
- The console blocks empty entries (policySchema), so only the API or another client reaches this.

## Impact / failure scenario
A statement with an empty action or resource never matches anything: an allow that grants nothing, or a deny that guards nothing, stored silently (the failure IAM-010 set out to prevent).

## Recommended fix
Add `validation.Required` inside `Each` for actions and resources (reject empty and whitespace-only entries) with a message per entry.

## Acceptance criteria
- [ ] `[""]` and `[" "]` as action or resource answer 400 with the entry named.
- [ ] Cases C-POL-24.04 and C-POL-24.05 pass without `knownBug`.

## Tests to add
- Go: `validation_policy_test.go` for empty and whitespace entries. Remove the `knownBug('IAM-037', …)` line from `web/e2e/tests/console/policies/statements.spec.ts`.
