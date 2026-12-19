# UIX-224: A duplicate role or client name is answered 409 but shown only as a toast: the Name field carries no error

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-07, C-ROL-24, C-CLI-16 and C-CLI-34) |
| Mode | Both |
| Component | `web/console/src/pages/roles/form/RoleAddOrUpdateForm.tsx:98-101` (`applyServerErrors` with `hintsFromFieldMap`), `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx:237-246` (keyword hints), `internal/iam/service_role.go:368,490`, `internal/client/service_client.go:570,896` |
| Standard | A duplicate is refused on the field, with the message beside the input (docs/qa/README.md, case E) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
Both forms route a server error onto a field by looking for the field's name in the message. The conflict messages are `<name> role already exist` and `<name> auth client already exists`: they carry the value the user typed, not the word "name", so nothing is routed. The user sees a toast that disappears; the Name input is not marked invalid, has no message and keeps `aria-invalid="false"`. The user form works because its message says "username" (case C-USR-07).

## Evidence
- Case C-ROL-07 posts an existing role name: one POST answers 409, the toast reads `qa-dup-43b03881 role already exist`, `getByRole('group')…getByRole('alert')` under Name never appears.
- Case C-ROL-24 (rename onto another role) and cases C-CLI-16 and C-CLI-34 (client create and rename) show the same.
- The structured `details` map the validation errors use is absent from the conflict response.

## Impact / failure scenario
A screen-reader user hears nothing once the toast is gone, and a sighted user cannot tell which field to change on a form with a dozen fields (the client form).

## Recommended fix
Return the conflict as a field error from the server (`details: {"name": "…"}`, as validation errors already do) and map it with the existing `BACKEND_FIELD_MAP`; or have both forms treat a 409 on create and update as a Name error.

## Acceptance criteria
- [ ] A duplicate role name and a duplicate client name show an error under the Name input, which is `aria-invalid`.
- [ ] Cases C-ROL-07, C-ROL-24, C-CLI-16 and C-CLI-34 pass without `knownBug`.

## Tests to add
- Console: form tests that answer the create with a 409 and expect the field error.
- Remove the `knownBug('UIX-224', …)` lines from the four cases.

## Fix 2026-12-19

`applyServerErrors` takes a `conflictField`, and `ParsedError` carries `isConflict` (set from the 409 in `useToast.parseError`). A 409 that names no field lands on the Name field of the role, client, service, API and permission forms and dialogs; the API form routes an identifier conflict to Identifier first.
