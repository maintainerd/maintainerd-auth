# UIX-372: Saving an app or a sign-up flow could erase settings that had not loaded

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console |

## Problem

Two edit forms load their record in two requests and write it back whole. When only the second request failed, the form opened with defaults and said nothing:

- **Client:** the save replaced the configuration. Custom settings, the mTLS thumbprint, claim mappings and session limits were gone. Reading the configuration has its own permission (`client:config:read`), so a role with `client:update` alone erased it on every save.
- **Registration flow:** the save sent an empty role list and the flow lost its roles.
- **Event types:** every switch read "on" when the saved states had not loaded.

## Fix

The form opens once everything it writes back has loaded. Until then it shows the skeleton; on a failure it says why and offers another try. Event types show no switch without the saved states.

## Tests

`ClientAddOrUpdateForm.test.tsx`, `RegistrationFlowAddOrUpdateForm.test.tsx`, `event-types/index.test.tsx`; by hand `wipe.mjs` (server fault, refusal, slow answer, compared with the database).

## Checked

The other screens that load and save read their record in one request, or show an error instead of the form.
