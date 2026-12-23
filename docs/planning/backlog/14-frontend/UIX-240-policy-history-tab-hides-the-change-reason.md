# UIX-240: The policy History tab never shows the change reason the edit form collects

| Field | Value |
|---|---|
| Status | ✅ Done (reason shown; the author is not sent by the API, see below) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-43) |
| Mode | Both |
| Component | `web/console/src/pages/policies/details/components/PolicyHistoryTab.tsx:57-80,102-107`, `internal/iam/handler_policy_history.go` (the list DTO carries no `change_reason` or author) |
| Standard | Version history says why and by whom a policy changed (the edit form promises "Recorded against this edit in the policy's version history") |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The edit form asks for a "Reason for this change" and says it is recorded in the version history so a reviewer can tell why the policy changed. The API stores it (`GET /policies/{id}/history/{n}` returns `change_reason`), but the History tab lists only "Version n" and a date, and the View dialog prints only the JSON document. The reason, and the author, are visible nowhere.

## Evidence
- Case C-POL-43: update with `change_reason: "moved to role reads"`; the History tab and the View dialog never contain it. Case C-POL-40 confirms the reason is stored.
- The list endpoint rows hold `uuid, version_number, name, description, policy_version, snapshot_at` only; the console reads `changed_by_user_id`, which the API does not send, so the "by <user>" branch never renders.

## Impact / failure scenario
The audit purpose of the reason is lost: reviewers see that a policy changed but not why or who changed it.

## Recommended fix
Return `change_reason` and the author in the list DTO and render them in each history row and in the View dialog.

## Acceptance criteria
- [ ] Each history row shows its change reason (when given) and author.
- [ ] Case C-POL-43 passes without `knownBug`.

## Tests to add
- Go: list history includes the reason. Console: `PolicyHistoryTab.test.tsx`. Remove the `knownBug('UIX-240', …)` line from C-POL-43 in `web/e2e/tests/console/policies/edit.spec.ts`.

## Resolution
The list DTO (`PolicyHistoryResponseDTO`) now carries `change_reason`, and the History tab prints it on each row and in the View dialog. The author is **not** part of this fix: a snapshot stores only the internal `changed_by_user_id`/`changed_by_client_id`, and exposing a user needs a cross-package lookup; the actor is recorded in the management audit log. The console's "by <user>" branch stays dormant until the API sends it.
