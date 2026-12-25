# UIX-299: The registration flow form lists system roles as assignable; the server refuses every one with a 403

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-REG-14, C-REG-15) |
| Mode | Both |
| Component | `web/console/src/pages/registration-flows/form/RegistrationFlowAddOrUpdateForm.tsx:465-500` (role checklist), `internal/idp/service_registration_flow.go` ("system roles cannot be assigned to a registration flow") |
| Standard | A control offers only values the server accepts (the Assign Roles dialog already filters system and inactive roles) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The Roles card of the create and edit form lists every role of the tenant, `registered` and `super-admin` included. Ticking one and saving is answered 403 "system roles cannot be assigned to a registration flow". The Assign Roles dialog on the details page filters system and inactive roles out (and says why); the form does not.

## Evidence
- C-REG-14 reads the form of a fresh tenant: the checklist shows `registered` and `super-admin`.
- C-REG-15 ticks one of them and saves: `POST /registration_flows` → 403 and a toast; nothing is created.

## Impact / failure scenario
An admin builds a flow, picks a role, and loses the form to a refusal the form could have prevented.

## Recommended fix
Filter `is_system` and inactive roles out of the form checklist, as `AssignRegistrationFlowRolesDialog` does (one shared helper).

## Acceptance criteria
- [ ] The form lists custom, active roles only.
- [ ] Case C-REG-14 passes without `knownBug`.

## Tests to add
- Console: `RegistrationFlowAddOrUpdateForm.test.tsx` (system role absent). Remove the `knownBug('UIX-299', …)` line from C-REG-14.
