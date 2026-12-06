# ECO-006: After setup locks, core's steward applier creates resource APIs and service clients that can never be used, and reports drift as "ensured"

| Field | Value |
|---|---|
| Status | 🟨 Partial — auth half done; core half deferred until core is built (ADR-0006); see ECO-036, ECO-037 |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code; the limitation is acknowledged in an in-code NOTE) |
| Mode | Ecosystem |
| Component | maintainerd `internal/authctrl/applier.go`, `internal/setup/steward.go`; maintainerd-auth `proto/maintainerd/auth/v1/api.proto`, `client.proto`, `internal/iam/service_api.go` |
| Standard | RFC 8707 / RFC 9068 §4 (the `aud` must equal the RS identifier) |

## Summary
Core provisions IAM wiring in two ways. During the setup window it calls auth's `SetupService.EnsureResourceAPI` / `EnsureControlClient`, which accept a caller-chosen API **identifier** (the audience, e.g. `https://secret.maintainerd.local`) and bind the client to an audience. After setup locks, the regular-surface applier uses `CreateAPI` / `CreateClient`. Those take no identifier (auth generates `api-<random>`) and no API grant. Any service added to the catalog after install, or any API/client deleted and re-created by the reconcile loop, therefore gets an audience that no service's `AUTH_AUDIENCE` can match and a client that cannot request it. The applier also matches objects by name only and never compares content, so edited permissions, policies, or audiences are reported as `ensured`.

## Evidence
`maintainerd/internal/authctrl/applier.go:292-307`:
```go
// NOTE: spec.Identifier (the audience) is NOT settable here. Auth's regular
// CreateAPI mints the identifier itself; only the setup-window
// EnsureResourceAPI accepted a caller-supplied one. An API provisioned
// through this path therefore carries auth's generated identifier ...
resp, cerr := a.apis.CreateAPI(ctx, &authv1.CreateAPIRequest{ TenantId: a.tenantID, Name: name, ...
```
`maintainerd-auth/internal/iam/service_api.go:198-203`: `identifier := fmt.Sprintf("api-%s", idSuffix)`. `maintainerd-auth/proto/maintainerd/auth/v1/api.proto:58-65`: `CreateAPIRequest` has no identifier field.

`maintainerd/internal/authctrl/applier.go:433-444`. `CreateClient` carries `ServiceId` and `config`, and no API grant. `client.proto:163-190` has no `api_identifiers` field. Compare the setup-window path, `maintainerd/internal/setup/steward.go:56-62,87-93`: `Identifier: spec.Identifier` and `Audience: spec.Audience`.

`maintainerd/internal/authctrl/applier.go:128-131,40-42`:
```go
// Every method is get-or-create: look the object up by name, create it only if
// absent, and never rewrite or delete.
// StatusEnsured means the object already matched — no write was made.
```
(`findService`/`findAPI`/`findClient`/`findPolicy` compare `GetName()` only.)

## Impact / failure scenario
- Adding a new platform service (storage, database…) after install: its API identifier is `api-xxxxxxxx`. The service is configured with `AUTH_AUDIENCE=https://storage.…`. No client can request that audience (`invalid_target`), and tokens minted for `api-xxxx` are rejected by the service. The service is unreachable.
- An operator deletes the secret API in auth's console. The next reconcile "heals" it with a random identifier, so secret's guard rejects every token. The report says `created`, which looks healthy.
- Someone removes a permission from core's control policy or alters an API: the reconcile reports `ensured` and never repairs it. This contradicts "core owns the wiring" in controlled mode.

## Root cause
Auth's regular gRPC surface is less expressive than the setup surface (identifier, API grants), and the applier was built to the narrower contract with a NOTE instead of a contract change. Name-only idempotency was chosen to avoid rewrites, but it gives up drift detection.

## Recommended fix
- Auth (area 05): add `identifier` to `CreateAPIRequest` (validated as an absolute URI, unique per tenant, and reserved against collisions), and add `api_identifiers` / an `AssignClientAPI` RPC for service-bound m2m clients, permission-gated like `service:*`.
- Core: pass `spec.Identifier` and link `spec.Audience`. Compare the desired spec with the observed object (identifier, permissions set, policy document, client grants) and either repair (for owned objects) or report `drifted` with a diff. Never report `ensured` on a mismatch.
- Add an alert when a catalog API's observed identifier differs from the configured audience.

## Acceptance criteria
- [ ] A catalog service added post-setup gets its configured identifier and a client that can mint `aud=<identifier>`.
- [ ] Deleting and reconciling an API restores the same identifier.
- [ ] A mutated policy or permission is reported as `drifted` (or repaired), not `ensured`.

## Tests to add
- Applier unit tests with fake clients: identifier passed through, API grant created, drift reported.
- Contract test against auth gRPC: post-setup `CreateAPI` with identifier, then a client_credentials token with that `audience`.

## Related
ECO-005, ECO-017 (REST identifiers are random). Area 05 (gRPC IAM surface).

## Fix 2026-11-28 (auth half)
Commit 85deb6b4 (see ECO-017): `CreateAPIRequest.identifier` (field 8) lets Core's applier create a catalog API with its configured audience after setup locks. Client↔API linking already exists (`AddClientAPIs`). Open in maintainerd: pass `spec.Identifier`, link `spec.Audience`, and report drift.

## Fix 2026-12-03
**Owner actions** (core holds uncommitted work):
1. Re-vendor `proto/maintainerd/auth/v1/api.proto` from maintainerd-auth. Core's copy lacks `CreateAPIRequest.identifier = 8` (checked 2026-12-03; see ECO-031). Then run `make proto`.
2. `internal/authctrl/applier.go:299` `EnsureResourceAPI`: pass `Identifier: spec.Identifier` in `CreateAPIRequest`, and delete the NOTE at `:292-298`. When `api != nil` and `api.GetIdentifier() != spec.Identifier`, record a drift failure (`a.fail(... fmt.Errorf("API %q has identifier %q, catalog wants %q", ...))`) instead of `StatusEnsured`. Auth identifiers have no update path, so drift is reported, not fixed.
3. `EnsureServiceClient`: link the client to the API whose identifier is `spec.Audience`, with `AddClientAPIs` on both the create and the already-exists paths. Without the link, auth refuses the client's `audience` with `invalid_target`. ECO-005 item 3 uses the same helper.
4. Tests: an applier fake asserts that `CreateAPIRequest.Identifier == spec.Identifier`, that a mismatching existing API is reported as failed, and that `AddClientAPIs` is called for `spec.Audience`.

## Update 2026-12-06 (ADR-0006)
- **Core half deferred** until core is built. Contract: [`docs/integration/core.md`](../../../integration/core.md) §5 (register a first-party app; `CreateAPI.identifier`) and §8 (idempotency: list by natural key, report drift, never delete and recreate).
- **New auth-side blockers found by the ADR-0006 audit:** ECO-036 (core cannot update or delete anything it provisioned, so "repair" is impossible) and ECO-037 (no idempotent create after setup). Drift must be *reported*, not repaired, until ECO-036 lands.
