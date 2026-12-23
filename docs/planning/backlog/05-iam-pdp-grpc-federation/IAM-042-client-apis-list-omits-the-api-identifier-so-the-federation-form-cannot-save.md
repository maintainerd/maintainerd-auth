# IAM-042: GET /clients/{id}/apis returns every API with an empty identifier, so the console cannot create or edit a workload identity federation

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-18 (every other C-WLI form case patches the response to get past this)) |
| Mode | Both |
| Component | `internal/client/handler_client.go:741-753` (the `APIResponseDTO` built for each client API leaves `Identifier` unset), `web/console/src/pages/workload-identity/form/WorkloadIdentityAddOrUpdateForm.tsx` (`linkedAudiences`, `onSubmit`) |
| Standard | The form's own rule (UIX-010 / IAM-004): the audience is the identifier of an active API linked to the client |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
The form derives the audiences it accepts from `GET /clients/{id}/apis`: `apis[].api.identifier`, active only. The handler maps the API to `APIResponseDTO` without `Identifier`, so every identifier is `""`. The "Linked APIs" quick-fill therefore never appears (the form says "This client has no linked API"), and `onSubmit` refuses any audience with "Must be the identifier of an active API linked to the selected client" before a request is sent. The server would accept it: `POST /workload-identity-federations` with the same audience answers 201.

## Evidence
- Case C-WLI-18: a client linked to an active API with identifier `https://api-…/wli`; in the form the quick-fill is missing and typing the identifier gives the audience error on submit.
- `GET /api/v1/clients/{id}/apis` returns `"identifier": ""` for the linked API, while `GET /api/v1/apis/{id}` returns the real value.
- Every other case of the area (C-WLI-01…16, 40…45, 69…75) answers that one request with the identifier from `GET /apis/{id}` to reach what it tests.

## Impact / failure scenario
A workload identity federation cannot be created or edited from the console at all, whatever the client and API. Only the API works. The feature that replaces stored secrets is unusable by the people it is for.

## Recommended fix
Set `Identifier: api.Api.Identifier` in the client-API mapping (and add the field to the service result if it is missing there). Keep the form rule as it is.

## Acceptance criteria
- [ ] `GET /clients/{id}/apis` returns each API's identifier.
- [ ] The form offers the linked APIs and saves with one of them.
- [ ] Case C-WLI-18 passes without `knownBug`, and `fixLinkedApiIdentifiers` in `web/e2e/tests/console/workload-identity/workload.ts` is deleted.

## Tests to add
- Go: a handler test that the DTO carries the identifier.
- Console: a form test with a linked API whose identifier is set.
- Remove the `knownBug('IAM-042', …)` line from C-WLI-18 and the patch helper.
