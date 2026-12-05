# OAU-028: Dynamically registered clients are never connected to an identity provider, so no user can complete a login with them

> 🔁 **Duplicate of [TEN-013](../04-tenancy-clients-setup/TEN-013-dcr-creates-clients-outside-registry-invariants.md)** (lead review 2026-10-15). Fix and track on TEN-013; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-013](../04-tenancy-clients-setup/TEN-013-dcr-creates-clients-outside-registry-invariants.md) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code); exact failure point (login page vs. token exchange) Likely — confirm by registering via `/oauth/register` and running a code flow |
| Mode | Both |
| Component | `internal/oauth/service_register.go`, `internal/oauth/validation_register.go`, `internal/oauth/types.go` |
| Standard | RFC 7591 §3.2.1 (a registered client must be usable with the metadata returned) |

## Summary
`POST /api/v1/oauth/register` *requires* a non-standard `identity_provider_id` field but never uses it: no `client_identity_providers` row is created. User resolution for a client (`FindBySubAndClientID`, `resolveUserSub`) only succeeds through an enabled client↔provider connection, so a DCR-registered client has no reachable users: the hosted login shows no connections for it, and even a user with an IdP session who reaches `/authorize` fails at the token endpoint with `server_error` when `resolveUserSub` finds no identity. The console path wires this connection (`ensureClientIdentityProviderConnection`); DCR does not.

## Evidence
`internal/oauth/validation_register.go:43-46` — `identity_provider_id` is required; `internal/oauth/types.go:421` defines it; `grep IdentityProviderID internal/oauth/service_register.go` → no use. Client creation `internal/oauth/service_register.go:169-180,222-239` creates only the client and its redirect URIs.
Reachability requirement: `internal/app/adapters_oauth.go:147-170,261-277` (joins `client_identity_providers … enabled = TRUE`). Token endpoint: `internal/oauth/service_token.go:281-286` returns `server_error` when `resolveUserSub` fails. Console equivalent: `internal/client/service_client.go:873-900`.

## Impact / failure scenario
An operator registers an app via RFC 7591 (e.g. from a CI pipeline), configures it in the RP, and every login fails ("no sign-in options" or `server_error: an unexpected error occurred` at code exchange) until someone manually connects the client to the tenant's identity provider in the console.

## Root cause
The DCR service was written against an older client model where identities were reachable without a connection row; the field was kept in the DTO but its handling was dropped.

## Recommended fix
In `Register`, inside the same transaction as the client insert, validate that `identity_provider_id` (or, if omitted, the tenant's default system provider — prefer making it optional per RFC 7591) belongs to the caller's tenant and create the `client_identity_providers` connection (reuse the client package's `ensureClientIdentityProviderConnection` via a port). Return the connection in the registration response metadata if useful.

## Acceptance criteria
- [ ] A client created via `/oauth/register` can complete an authorization-code + PKCE login for a user of the tenant's default provider without manual console steps.
- [ ] An `identity_provider_id` from another tenant is rejected.

## Tests to add
- Service test: Register creates the connection row in the same transaction; cross-tenant provider → `invalid_request`.

## Related
OAU-034 (DCR redirect validation / non-transactional writes), OAU-024 (DCR credentials and Basic decoding). Area 04 (client model).
