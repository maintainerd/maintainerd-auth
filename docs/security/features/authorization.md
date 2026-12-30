# Permissions & tenants — security self-audit

_Roles, permissions, admin actions and keeping one tenant out of another._

This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what "self-audit" means here.

## AUTHZ-ADMIN — Protected
*Seen in ~492 CVEs of comparable products.* Examples: CVE-2026-82434, CVE-2026-33494, CVE-2025-34063, CVE-2026-67330, CVE-2026-155594.

**Attack.** Act beyond your role: escalate a permission, act on a more privileged admin, reach an admin API, or an IDOR to another user's object.

**Our control.** Every management route carries a permission guard the seeder test proves is seeded; an admin cannot act on a more privileged admin; reads and writes are scoped to the caller's tenant and resource.

**Where.** `internal/platform/middleware/permission_middleware.go, internal/user/service_user.go (AssertCanManageUser), internal/server/route_authz_table_test.go`

**Proof.** `AdminChanges_RefuseAMorePrivilegedUser`, `ClientService_AddClientAPIPermissions_EscalationGuard`, `TestRootIT_AdministersAnotherTenant`

## AUTHZ-TENANT — Protected
*Seen in ~88 CVEs of comparable products.* Examples: CVE-2025-34063, CVE-2026-91998, CVE-2026-62261, CVE-2026-15630, CVE-2026-155594.

**Attack.** Read or change another tenant's users, clients, tokens or settings, even inside your own login.

**Our control.** Every query is tenant-scoped; introspection and revocation refuse another tenant's token; a suspended or deactivated tenant is gated.

**Where.** `internal/platform/middleware/cross_tenant.go, internal/oauth/service_token.go (callerMayIntrospect)`

**Proof.** `Introspect_TokenOfAnotherTenantsClientIsInactive`, `TestSessionRevocation_AdminSuspendsUser`, `OAuthSessionService_EndSession_HintFromAnotherTenantIsNoHint`

