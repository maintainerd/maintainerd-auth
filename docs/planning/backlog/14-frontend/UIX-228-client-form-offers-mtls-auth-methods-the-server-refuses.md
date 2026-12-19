# UIX-228: The client form offers TLS Client Auth and Self-Signed TLS Client Auth, which the server refuses on save

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-09) |
| Mode | Both |
| Component | `web/console/src/pages/clients/form/clientTypeConfig.ts:64-71` (`CONFIDENTIAL_AUTH_METHODS`), `internal/client/client_matrix.go:44-51` (`clientAuthMethodIsUnimplemented`) |
| Standard | The console offers only what the server accepts (UIX-010) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
Confidential client types list six token endpoint auth methods. The server does not implement the two mutual-TLS methods and answers 400 when a client is saved with one. The form has no client-side rule for it, so the operator completes a long form and learns about it from a toast.

## Evidence
- Case C-CLI-09 opens the "Token Endpoint Auth Method" select for a traditional client: `TLS Client Auth` and `Self-Signed TLS Client Auth` are among the options.

## Impact / failure scenario
A saved attempt fails late, after the operator has filled the form; nothing is written.

## Recommended fix
Drop the two methods from `CONFIDENTIAL_AUTH_METHODS` until the server supports them (or disable them with a "not available yet" hint).

## Acceptance criteria
- [ ] The select offers only methods the server accepts.
- [ ] Case C-CLI-09 passes without `knownBug`.

## Tests to add
- Console: a `clientTypeConfig` test that every offered method is in the server's implemented set.
- Remove the `knownBug('UIX-228', …)` line from case C-CLI-09.

## Fix 2026-12-19

`tls_client_auth` and `self_signed_tls_client_auth` are removed from `CONFIDENTIAL_AUTH_METHODS`; a test checks every offered method is in `CLIENT_AUTH_METHODS`.
