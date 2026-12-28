# OAU-051: Dynamic client registration refuses standard requests

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/oauth/service_register.go`, `internal/oauth/validation_register.go` |

## Summary
`POST /oauth/register` could not be used with a standard client library:

- it demanded `identity_provider_id`, an internal database number that the server then ignored;
- it demanded `redirect_uris` from an app that only uses `client_credentials`, and registered it as a web application;
- a refusal had our own error shape, not `invalid_redirect_uri` / `invalid_client_metadata` (RFC 7591 §3.2.2);
- the answer left out the registered `scope` (§3.2.1);
- a redirect address with a wildcard host was accepted, though addresses are compared exactly, so no sign-in could ever match it. The console accepted it too.

## Fix
Nothing outside the RFC is asked for. An app without `authorization_code` needs no redirect address and becomes machine-to-machine, with no sign-in method attached. Refusals use the codes of the RFC. `scope` is returned. A wildcard host is refused at both doors.

## Not changed
The route still needs `client:create` but no fresh second factor, unlike the console: scripts use it. This was decided before (`stepUpExemptions`). The new app gets no permission until somebody grants it.

## Proof
`TestRegister_MachineToMachine`, `TestOAuthRegisterHandler_RefusalCodes`, `TestDynamicClientRegistration_PersistsOnPostgres`; 19 requests by hand (`tools/scripts/dcr.mjs`).
