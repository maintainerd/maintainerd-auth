# TEN-027: The API accepts client names with capitals, spaces and symbols and treats "QA-X" and "qa-x" as two clients

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-CLI-15 and C-CLI-135) |
| Mode | Both |
| Component | `internal/client/validation_client.go:23-25` (`Length(3, 50)` only), `internal/client/repository_client.go:269-272` (`name = ?`), `web/console/src/lib/validations/clientSchema.ts` (`CLIENT_NAME_PATTERN`) |
| Standard | The server enforces every rule the console shows (roles do: `validation_role.go:11,16-18`) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
The console limits a client name to `^[a-z0-9_-]+$`; the server only checks the length, and its uniqueness check compares the exact string. A crafted request can create `Has Space!`, `UPPER-CASE` or `dots.and/slashes`, and `QA-X` next to `qa-x`. Role names, usernames and tenant names are held to their pattern and case on the server.

## Evidence
- Case C-CLI-15: `POST /clients` with `Has Space!-1a2b`, `UPPER-CASE-1a2b` and `dots.and/slashes-1a2b` answers 201 for all three (expected 400).
- Case C-CLI-135: a second client named `QA-EXISTS-…` is created next to `qa-exists-…` (expected 400 or 409).

## Impact / failure scenario
Two clients whose names differ only by case are indistinguishable in a listing and in audit lines; names with spaces and slashes break tools that use the name as a path or a label.

## Recommended fix
Add the same `Match(^[a-z0-9_-]+$)` rule to `ClientCreateRequestDTO` and `ClientUpdateRequestDTO`, and compare names case-insensitively in `FindByNameAndTenantID` (existing mixed-case names need a migration plan).

## Acceptance criteria
- [ ] A client name outside the slug is refused with 400.
- [ ] A name equal to an existing one in another case is refused.
- [ ] Cases C-CLI-15 and C-CLI-135 pass without `knownBug`.

## Tests to add
- Go: validation tests for the name pattern; a repository test for case-insensitive lookup.
- Remove the `knownBug('TEN-027', …)` lines from cases C-CLI-15 and C-CLI-135.
