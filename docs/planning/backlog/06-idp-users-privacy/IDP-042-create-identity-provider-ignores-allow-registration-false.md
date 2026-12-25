# IDP-042: POST /identity_providers ignores allow_registration=false: the provider is created with registration allowed

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-IDP-24) |
| Mode | Backend |
| Component | `internal/idp/service_provider.go` (create), `internal/idp/types.go` (create DTO) |
| Standard | A request field is saved as sent |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The create form has an Allow registration switch (default on). Switching it off sends `allow_registration: false`; the created provider reads `allow_registration: true`. The update path stores the value.

## Evidence
- C-IDP-24 and a crafted `POST` with `allow_registration:false` both return and read back `allow_registration: true`.

## Impact / failure scenario
A provider meant to block self-registration is created allowing it until someone edits it.

## Recommended fix
Persist the field on create (a pointer in the DTO so an omitted field defaults to true and an explicit false is kept).

## Acceptance criteria
- [x] A provider created with allow_registration=false has it off.
- [x] Case C-IDP-24 passes without `knownBug`.

## Tests to add
- Go: create service test. Remove the `knownBug('IDP-042', …)` line.

## Fix 2026-12-24
- Root cause: the `IdentityProvider.AllowRegistration` column carried a GORM `default:true` tag, so an explicit `false` was dropped from the INSERT and the stored value became the column default (true). The tag is removed (the service always sets the value; the DB default stays). The create DTO field is a `*bool`, so an omitted `allow_registration` still means true and an explicit false is kept.
- Tests: `TestIdentityProvider_Create_InsertsAnExplicitFalseAllowRegistration` (fails with the tag), `TestIdentityProviderHandler_Create_AllowRegistration`. C-IDP-24 no longer carries `knownBug`.
