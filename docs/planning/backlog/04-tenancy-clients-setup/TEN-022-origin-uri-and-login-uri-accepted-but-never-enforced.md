# TEN-022: `origin_uri` ("Allowed Origins") and `login_uri` are accepted, stored and shown in the console, but nothing in the server ever reads them

> ⚖️ **Lead review correction** (lead review 2026-10-15): Severity raised from Low to match ECO-016: the console offers this field to integrators as the way to allow their origin, and it silently does nothing.

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/client/validation_client.go`, `internal/shared/constants.go`, `internal/setup/seeder/007_client_uri.go`, `web/console/src/pages/clients/**` |
| Standard | plan/auth/README.md house rule: "registry-accepted but unimplemented is not a state a feature may stay in" |

## Summary
The client URI registry has five types. `redirect_uri`, `logout_uri` and `cors_origin_uri` drive runtime behaviour. `origin_uri` (labelled "Allowed Origins — Browser origins allowed to call this client") and `login_uri` ("Where users are directed to begin login") are write-validated, seeded, listed and editable, but no server code reads them. An operator who fills "Allowed Origins" for a SPA expects CORS to work, and it does not (TEN-012).

## Evidence
`internal/client/validation_client.go:145` — both types accepted.

Repository-wide search: `ClientURITypeOrigin` is referenced only by the DTO allow-list and the seeder (`internal/setup/seeder/007_client_uri.go:31,37`). `ClientURITypeLogin` is referenced only by the DTO and by the registration-time redirect validation in `CreateURI`/`UpdateURI` (`internal/client/service_client.go:1523,1630`). There is no runtime consumer for either.

`web/console/src/pages/clients/details/components/ClientUris.tsx:14-27` and `form/clientTypeConfig.ts:75-79` — both are shown as editable for SPA clients.

## Impact / failure scenario
Configuration that looks security- and function-relevant does nothing. Operators debugging CORS failures change the wrong field. The house rule exists to prevent exactly this state.

## Root cause
URI types were added to the registry before their features existed.

## Recommended fix
- Remove `origin_uri` (fold it into the single origins model of TEN-012). Either implement `login_uri` (OIDC `initiate_login_uri`, Third-Party-Initiated Login §4) or remove it.
- Reject both at write time until implemented, and migrate existing rows (pre-release: edit migration 020 in place per the create-only rule).

## Acceptance criteria
- [ ] Writing `origin_uri` or `login_uri` returns 400 (or the type has a runtime effect with tests).
- [ ] The console no longer offers inert fields.

## Tests to add
- Validation test rejecting the removed types.
- If `login_uri` is implemented: discovery/third-party-initiated login test.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [ECO-016](../08-ecosystem-sdk-integration/ECO-016-allowed-origins-field-is-inert-only-cors-origins-works.md)
TEN-012.

## Fix 2026-11-28
`cors_origin_uri` is THE web-origin type: it is what the CORS resolver, setup and the middleware docs already used. The two inert types are now refused at write time.
- `internal/client/validation_client.go`: URI DTO accepts only `redirect_uri`, `logout_uri`, `cors_origin_uri` (and allows up to 2048 chars, matching the column).
- `internal/client/service_client.go` `validateClientURIWrite`: the same refusal on the service path, so gRPC `CreateClientURI`/`UpdateClientURI` (no DTO) are covered.
- Existing data keeps working: `CORSOriginResolver.refresh` reads legacy `origin_uri` rows as extra origins, so an "Allowed Origins" value an operator already saved now does what its label said. Rows stay deletable; the CHECK constraint is unchanged, so no ALTER is needed. Legacy `login_uri` rows stay listed (as "Login URI (unused)") and deletable.
- Console: the Login URI and "Allowed Origins" fields are gone. One "Allowed Web Origins" list remains; it loads legacy `origin_uri` rows, and saving rewrites them as `cors_origin_uri`. The inert `cors_enabled` toggle (the server never read it) is removed.
- `login_uri` was not implemented as OIDC `initiate_login_uri` (out of scope); it is simply no longer writable.

Tests: `TestClientService_URIWriteValidation` (origin_uri/login_uri refused on create and update, no repo write).
