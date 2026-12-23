# UIX-254: Resend, Assign Roles (registration flow) and Connect a client accept a second click while the first request is in flight

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-41, C-REG-77, C-IDP-97) |
| Mode | Both |
| Component | `web/console/src/pages/invitations/details/InviteDetailsPage.tsx:101-108` (Resend button), `web/console/src/pages/registration-flows/details/components/AssignRegistrationFlowRolesDialog.tsx:198-214`, `web/console/src/pages/identity-providers/details/components/ConnectClientDialog.tsx` |
| Standard | A double click on a submit button sends exactly one write (docs/qa/README.md, case F). Same class as UIX-219 and UIX-226 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
UIX-219 and UIX-226 closed the double click on the dialogs they listed. Three more buttons still send a second request when clicked twice with no pause: the invitation details Resend button, the registration flow Assign Roles dialog and the identity provider Connect a client dialog. Each is disabled from the mutation's `isPending`, which only flips after the next render, so the second click of a double click goes through.

## Evidence
- C-INV-41: `rapidClick` on Resend sends two `POST /invite/{id}/resend` and two mails.
- C-REG-77: two `POST /registration_flows/{id}/roles`.
- C-IDP-97: two `POST /clients/{id}/identity_providers` for the one client.

## Impact / failure scenario
A second assign or connect is refused or repeated work (409/duplicate role); a second resend mails the invitee twice.

## Recommended fix
Guard the handler with a ref set synchronously on the first click (or the shared `useSubmitOnce` of the fixed dialogs) and disable the button from it.

## Acceptance criteria
- [ ] A double click on each of the three buttons sends one request.
- [ ] Cases C-INV-41, C-REG-77 and C-IDP-97 pass without `knownBug`.

## Tests to add
- Console: one component test per button (two clicks, one mutation). Remove the three `knownBug` lines.
