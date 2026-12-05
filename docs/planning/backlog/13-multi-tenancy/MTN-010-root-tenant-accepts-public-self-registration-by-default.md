# MTN-010: The root tenant accepts public self-registration by default, so anyone on the internet can create an account in the platform's IT tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/secpolicy/defaults_setting.go`, `internal/setup/seeder/006_client.go`, `internal/setup/seeder/012_security_setting.go`, `migration/019_create_clients_table.go`, `internal/authn/service_register.go`, `internal/user` (membership candidates) |
| Standard | MTN-001 item 1 (root tenant is for platform IT), Keycloak `master` realm (registration off by default), CIS hardening (no self-service sign-up on admin realms) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Every tenant, including the root tenant, is seeded with `registration.self_registration_enabled = true`. Its system clients get `allow_registration = TRUE` by column default. The root tenant's identity and console client ids are public: the bootstrap response for the bare host returns them. So `POST /api/v1/register?client_id=<root client>` on the public port creates an active account in the root tenant, with the `registered` role, once its email is verified.

The root tenant is meant to hold platform IT only. It is also:
- the pool root IT picks tenant members and owners from (`/users/membership-candidates`, MTN-006);
- the tenant whose principals pass the "token tenant is root" checks (MTN-004, check A).

## Evidence
- Default for every tenant: `internal/secpolicy/defaults_setting.go:73-74` (`"self_registration_enabled": true`). It is seeded unchanged for the root tenant (`setup/seeder/012_security_setting.go:11-37`, no root override).
- System clients allow registration: `migration/019_create_clients_table.go:53` (`allow_registration BOOLEAN NOT NULL DEFAULT TRUE`). `setup/seeder/006_client.go:60-111` does not set it.
- The registration path checks only those two flags for the client's tenant: `internal/authn/service_register.go:434-456`.
- The client id is public: `GET /api/v1/tenant?domain=<bare host>` returns `client` for the surface (`internal/tenant/handler_tenant.go:260-272`).
- Root principals are trusted by token tenant alone in several checks: `handler_tenant.go:136,179,673-683`, `handler_tenant_grpc.go:68-81,135-145`.

## Impact
- Strangers populate the IT tenant. They appear in root IT's member-candidate picker next to real operators, where they can be picked by name or lookalike email.
- They sit one policy mistake away from tenant-management permissions. A root-wide role or policy grant (for example a broad `*` policy attached to `registered` by mistake) applies to them, and check A then lets them act on every tenant.
- Abuse surface: SMS and email sends and throttle keys from the root tenant's budget (MTN-015).

## Root cause
The root tenant is seeded with the same baseline as a customer tenant. Nothing marks it as a closed, operator-only pool.

## Recommended fix
1. **Seed the root tenant closed.** In setup's seeding of the root tenant, set `registration.self_registration_enabled = false` and `allow_registration = false` on both system clients. Regular tenants keep today's defaults.
2. **Enforce it in code, not only by seed.**
   - In `RegisterPublic`, `RegisterInvitePublic` and federated JIT provisioning, refuse self-service sign-up into the root tenant unless the operator sets an explicit opt-in. That opt-in is a separate root-only setting, for example `root_self_registration_allowed`, default false, step-up to change.
   - Invites issued by root IT keep working.
3. **Migration for existing deployments:** set the flags on the existing root tenant. Report (do not delete) root accounts that hold only the `registered` role and no `tenant_members` row, so the operator can review them.
4. Optional: exclude root accounts with only `registered` from `membership-candidates`.

Preserves: regular tenants' self-registration, root-IT invites, setup's admin creation, and federated login for existing root users.

## Acceptance criteria
- [ ] A fresh install refuses `POST /register` for both root system clients with 403 `self-registration is disabled`.
- [ ] Re-enabling it for the root tenant requires the explicit root-only opt-in, with step-up.
- [ ] Regular tenants still register by default.

## Tests to add
- Seeder test: the root tenant's registration config and system clients are closed; a regular tenant's are open.
- `service_register_test.go`: root-tenant client with the default config → 403; regular tenant → success.
- Integration: bootstrap the bare host, then try to register → 403.

## Related
TEN-002, MTN-004, MTN-006, MTN-009, MTN-015, `docs/features/registration-and-invites.md`.

## Fix 2026-12-03
- `setup/seeder/012_security_setting.go`: when the tenant is the root (`is_system`), the seeded `registration_config.self_registration_enabled` is `false`.
- `setup/seeder/006_client.go`: the root tenant's two system clients are created with `allow_registration = false`. This is set on create only, so an operator's later change survives re-provisioning.
- Setup and admin tenant creation both go through `SeedTenant` after `is_system` is set, so this covers seed and setup alike. Regular tenants keep both open, and both settings stay editable through the existing step-up-gated settings and client routes.
- Federated JIT into the root tenant is also closed by default, because `service_federation.go` checks `SelfRegistrationEnabled`. Invites still work: they check the IdP's flag, not these two.
- `docs/features/registration-and-invites.md`: the default is documented.

Tests:
- `tests/integration/root_registration_test.go` `TestRootTenant_SelfRegistrationClosedByDefault` (real Postgres plus the public router): after setup, `POST /api/v1/register?client_id=<root identity client>` gets 403 "self-registration is disabled". The root tenant's setting and clients are closed; a regular tenant seeded by `SeedTenant` is open. It **fails without the fix** (registration succeeds).

DB: an existing dev DB keeps its open root. To close it:
- `UPDATE security_settings SET registration_config = jsonb_set(registration_config,'{self_registration_enabled}','false') WHERE tenant_id = (SELECT tenant_id FROM tenants WHERE is_system);`
- `UPDATE clients SET allow_registration = false WHERE is_system AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system);`
