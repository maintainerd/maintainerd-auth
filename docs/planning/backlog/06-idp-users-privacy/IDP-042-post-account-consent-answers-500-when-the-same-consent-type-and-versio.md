# IDP-042: POST /account/consent answers 500 when the same consent type and version is recorded twice

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-130) |
| Mode | Both |
| Component | `internal/user/handler_user_consent.go` `RecordConsent`, `internal/user/repository_user_consent.go` |
| Standard | A duplicate is answered 409 or idempotently, never 500 (docs/qa/README.md case E) |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
Recording a consent that already exists for the user (same `consent_type` and `policy_version`, accepted) answers `500 {"error":"Failed to record consent"}`. The ledger is meant to be append-only, and the same call after a withdrawal also fails.

## Evidence
- Case I-ACC-130: two identical `POST /account/consent {"consent_type":"data_processing","policy_version":"v1"}` → 200, then 500.
- Reproduced after a withdrawal of the same type and version: 500.

## Impact / failure scenario
A client that retries a timed-out consent call, or re-asks after a withdrawal under an unchanged policy version, gets a server error and cannot re-grant consent.

## Recommended fix
Find the unique constraint that rejects the insert; make a duplicate idempotent (200, or 409 with a message), and let a grant after a withdrawal append a new row.

## Acceptance criteria
- [ ] A duplicate record answers 200 or 409.
- [ ] Case I-ACC-130 passes without `knownBug`.

## Tests to add
- Go: duplicate and grant-after-withdraw cases. Remove the `knownBug('IDP-042', …)` line in `web/e2e/tests/identity/account/data.spec.ts`.
