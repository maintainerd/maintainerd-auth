# UIX-303: A duplicate identity provider name or issuer is answered 409 but shown only as a toast: no field carries the error

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-IDP-15, C-IDP-25, C-IDP-33) |
| Mode | Both |
| Component | `web/console/src/pages/identity-providers/form/IdentityProviderAddOrUpdateForm.tsx` (`applyServerErrors` with `hintsFromFieldMap`), `internal/idp/service_provider.go` conflict messages (`<name> idp already exists`, `A record with these values already exists`) |
| Standard | A duplicate is refused on the field, with the message beside the input (docs/qa/README.md, case E). Same class as UIX-224 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
UIX-224 routes a 409 that names no field onto the Name field of the role, client, service, API and permission forms. The identity provider form was not changed: a duplicate name is toasted as `<name> idp already exists` (no "name" keyword) and a duplicate issuer, which the schema makes unique per tenant, as `A record with these values already exists`. No input is marked invalid.

## Evidence
- C-IDP-15 and C-IDP-33: create/rename onto an existing name: one POST answers 409, the toast reads `qa-idp-… idp already exists`, `getByRole('group')…getByRole('alert')` under Name never appears.
- C-IDP-25: a second provider with an existing issuer: 409 `A record with these values already exists`, nothing on the Issuer field.

## Impact / failure scenario
The person cannot tell which field to change once the toast is gone; screen-reader users hear nothing.

## Recommended fix
Pass `conflictField: "name"` as the other forms do; for the issuer unique index return a field-keyed detail (`details: {"issuer": …}`) and map it.

## Acceptance criteria
- [x] A duplicate name is shown under Name and a duplicate issuer under Issuer, both `aria-invalid`.
- [x] Cases C-IDP-15, C-IDP-25 and C-IDP-33 pass without `knownBug`.

## Tests to add
- Console: form test with a 409. Remove the three `knownBug('UIX-303', …)` lines.
