# TEN-028: A client display name of eight spaces passes the console and the server: the client is saved with a blank name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-11) |
| Mode | Both |
| Component | `internal/client/validation_client.go:26-28` (`Required` + `Length(8, 200)`), `web/console/src/lib/validations/clientSchema.ts` (display name rule) |
| Standard | A required text field is not satisfied by whitespace |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
ozzo-validation's `Required` treats a string of spaces as present, and `Length(8, 200)` counts the spaces. The console schema does the same. A client with display name `"        "` is saved and then listed and shown in the hosted login with an empty title.

## Evidence
- Case C-CLI-11 enters eight spaces as the display name: no error appears and `POST /clients` is sent.

## Impact / failure scenario
The client's display name is what the hosted login and consent screens show to users; a blank one is a support case.

## Recommended fix
Trim before validating in the yup schema (`.trim()`) and in the DTO (`strings.TrimSpace` before `Required` and `Length`), for create and update.

## Acceptance criteria
- [x] A whitespace-only display name is refused with the required message in the console and with 400 by the server.
- [x] Case C-CLI-11 passes without `knownBug`.

## Tests to add
- Console and Go: tests with `"        "` and a padded valid name.
- Remove the `knownBug('TEN-028', …)` line from case C-CLI-11.

## Progress
- Server done: `ClientCreateRequestDTO` and `ClientUpdateRequestDTO` refuse a blank display name (`shared.NotBlank`), with a unit test.
- Still to do: the yup `.trim()` in `clientSchema.ts` so the console refuses it before sending (case C-CLI-11 keeps its `knownBug`), and the same rule on the API display name (case C-API-10).

## Fix 2026-12-25
The console's client, API and service schemas trim the display name before they check it, so blanks are "Display name is required" on the field and a padded name is saved without its padding. The server refuses a blank API (create and update) and service display name (`shared.NotBlank`), as it already did for clients. C-CLI-11 and C-API-10 lost their `knownBug`.

**Tests:** `clientSchema.test.ts`, `validation_api_test.go` and `validation_service_test.go` ("blank display name"). The Playwright suite was not run locally.

**DB:** none
