# TEN-013: Dynamic Client Registration builds clients outside the registry's rules: they cannot log anyone in, redirect URIs get weaker validation, secrets are stored reversibly, and a second registration fails with 500

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code); end-to-end login failure is Likely (needs runtime check: complete an authorization-code login with a DCR-registered client) |
| Mode | Both |
| Component | `internal/oauth/service_register.go` (`Register`), compared with `internal/client/service_client.go` (`Create`, `CreateURI`) |
| Standard | RFC 7591 §2 / §3.2.1, OAuth 2.0 Security BCP (RFC 9700) §4.1.3, OIDC Core §3.1.2.1 |

## Summary
RFC 7591 registration (`POST /api/v1/oauth/register`, control plane) is a second, hand-written client-creation path. It does not reuse `clientService.Create`, so none of that path's invariants apply. The resulting client has no `domain`, which every login path refuses. It has no identity-provider connection, so the login page has nothing to offer. Its redirect URIs only pass a scheme denylist. It always stores an AES-reversible copy of the secret. And because every unnamed registration is called "Registered Client" (and `(tenant_id, name)` is unique), the second one in a tenant fails with a 500. URI writes happen outside a transaction, and failures are swallowed.

## Evidence
`internal/oauth/service_register.go:121-133` — the only redirect check is the dangerous-scheme denylist (no `ValidateRegisteredRedirectURI`, so `http://` to routable hosts, fragments, userinfo and relative URIs are accepted):
```go
safeURI := security.SanitizeInput(uri)
...
if err := security.ValidateRedirectURI(safeURI); err != nil {
```
Compare `internal/client/service_client.go:1520-1527`, where the console path applies `ValidateRegisteredRedirectURI`.

`service_register.go:169-180` — the `Client` literal sets no `Domain` and no `RequireConsent`/`AllowRegistration`, and no `ensureClientIdentityProviderConnection` call follows `Create` (`:221`). Login refuses such a client: `internal/authn/service_login.go:290-293` (`client.Domain == nil || *client.Domain == ""`), with the same check in magic link, SMS, register and MFA (`internal/authn/service_magic_link.go:211`, `service_sms_login.go:218`, `internal/authn/service_register.go:434`, `service_login.go:1218`). The hosted login form posts the app's own `client_id` (`web/identity/src/pages/login/components/LoginForm.test.tsx:114`).

`service_register.go:184-203` — `SecretEncrypted` is always written for confidential clients. `Create` writes it only for `client_secret_jwt` (`service_client.go:750-765`), because otherwise it is "a credential store with no consumer".

`service_register.go:144-147` — the default name is the constant "Registered Client". `uq_clients_tenant_name` (`migration/019_create_clients_table.go`) then makes the second unnamed registration fail inside `clientRepo.Create` (`:221`), which is mapped to `server_error`.

`service_register.go:228-239` — redirect URIs are inserted after the client commits, outside any transaction, and errors are only recorded on the span:
```go
if _, uerr := s.clientURIRepo.Create(clientURI); uerr != nil {
	span.RecordError(uerr)
}
```
The response still echoes all `redirect_uris` as registered.

## Impact / failure scenario
- Standards-based registration (the path an external app's tooling uses) returns a `client_id` that cannot sign anyone in. This directly contradicts the owner's "register the app and it works".
- An operator using DCR can register redirect URIs the console would reject, such as plain `http://` codes over the network.
- Every confidential DCR client leaves a decryptable secret at rest.
- Name collisions and partial URI writes leave the registry inconsistent, with a success response.

## Root cause
DCR does not delegate to the client domain service, so every invariant added to `clientService.Create` since then is missing from it.

## Recommended fix
- Re-implement `Register` as a thin mapper onto `clientService.Create` and `CreateURI` (one transaction), with an RFC 7591 → registry translation:
  - `client_name` → `display_name`
  - unique `name` derived from `client_id`
  - `domain` derived from the first redirect URI's host (see TEN-014)
  - `identity_provider_id` omitted → built-in provider
- Apply `ValidateRegisteredRedirectURI` per URI and fail the registration (RFC 7591 `invalid_redirect_uri`) on the first invalid one.
- Store `secret_encrypted` only for `client_secret_jwt`.
- Return `invalid_client_metadata` rather than `server_error` on validation and constraint failures.

## Acceptance criteria
- [ ] Two DCR registrations without `client_name` in the same tenant both succeed.
- [ ] A DCR-registered `authorization_code` client can complete hosted login and a code exchange.
- [ ] `http://example.com/cb` and `https://a/cb#frag` are rejected with `invalid_redirect_uri`.
- [ ] A `client_secret_basic` DCR client has `secret_encrypted IS NULL`.
- [ ] A failing URI insert rolls back the client.

## Tests to add
- Service tests on `Register` for each case above (sqlmock or test DB).
- An end-to-end (integration) test: DCR register → authorize → login → token.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [OAU-028](../02-oauth-oidc-flows/OAU-028-dcr-clients-never-connected-to-identity-provider.md)
TEN-014 (`domain` is mandatory for login), TEN-012, TEN-024. OAuth-flows area owns RFC 7592 read/update semantics.

## Fix 2026-11-28 (sweep)
- Re-verified on HEAD: OAU-034 and `c583fc24` already gave DCR the console's redirect rule (`invalid_redirect_uri`), `secret_encrypted` only for `client_secret_jwt`, a unique `name` keyed on the generated client_id, and one transaction for client + URIs.
- Left, now fixed in `internal/oauth/service_register.go`: `domain` = host of the first redirect URI (login refuses a client without one); the tenant's built-in `maintainerd` identity provider is connected (`client_identity_providers`, default, enabled) inside the registration transaction, like the console's create; `require_consent` is on (choice: Keycloak's anonymous-DCR "consent required" default; a dynamically registered app is third-party); a client-matrix refusal is `invalid_client_metadata` (RFC 7591 §3.2.2) instead of `invalid_request`.
- Not done: `Register` still does not call `clientService.Create` (that path requires an acting principal DCR does not have); the invariants it needs are applied in place. The grant-type allowlist refusal still answers `invalid_request`.
- Tests: `TestRegister_ClientIsUsableByHostedLogin/{web,loopback}` (fails on the old code via `-overlay`); on Postgres, `TestDynamicClientRegistration_PersistsOnPostgres` now checks the domain, `require_consent` and the default built-in connection; `registerTxDB` now expects the provider lookup and connection insert; the matrix case expects `invalid_client_metadata`.
