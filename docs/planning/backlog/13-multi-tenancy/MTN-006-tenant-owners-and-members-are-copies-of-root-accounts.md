# MTN-006: Tenant owners and members can only be copies of root-tenant accounts (password hash included), the `admin` member role means nothing, and any member holding `tenant:update` can remove other members

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_member.go`, `internal/tenant/validation_member.go`, `internal/user/service_user.go` (`EnsureUserInTenant`), `internal/invite`, `migration/050_create_tenant_members_table.go`, console members page |
| Standard | MTN-001 item 5, Keycloak (a realm's admins are users of that realm), Cognito (pool admins are not pool users), NIST SP 800-63B §5.1.1 (credentials are not shared across services) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
A regular tenant's owner and members must already exist in the **root** tenant. `CreateByUserUUID` refuses anyone else, and only root IT may call it. The member is then **copied** into the tenant with the root account's password hash and profile. As a result:
- **Every customer's owner holds an account in the platform's IT tenant.** That pool is open to public self-registration by default (MTN-010).
- **The same password is valid in two tenants** until one side changes it.
- **Root IT administers a tenant by becoming a copied super-admin inside it**, not through a scoped, audited cross-tenant grant (MTN-004).

The role model is also loose:
- `tenant_members.role` admits `admin`, which no code reads.
- `DeleteByUUID` lets any member of the tenant who holds `tenant:update` remove other non-owner members, although MTN-001 says a member "only belongs".

## Evidence
- Only root IT adds members, and only from the root pool: `service_member.go:219-224` ("only system tenant administrators can add tenant members") and `:236-251` ("user must exist in the system tenant before being added to a tenant").
- Copy with credentials: `internal/user/service_user.go:2563-2690` (`EnsureUserInTenant`). It copies `Password: source.Password` and `IsEmailVerified: source.IsEmailVerified` (`:2632-2633`) and the default profile.
- `admin` has no meaning:
  - `migration/050_create_tenant_members_table.go:31`: `CHECK (role IN ('owner', 'admin', 'member'))`.
  - `validation_member.go:17,36,45` accept it.
  - `shared.TenantRoleAdmin` (`constants.go:38`) is never referenced.
- Removal by plain members: `service_member.go:519-533` only calls `authorizeManager`, which accepts any member of the target tenant (`:598-621`). Role changes are owner-only (`:391`), but removal is not.

## Impact
- The root tenant holds customer identities that do not belong there, so a root compromise or root-wide policy mistake reaches every customer owner. It also makes the "who is root IT" check depend on membership rows (MTN-004).
- Shared credential material across tenants: one tenant's password-reset flow and breach do not reach the other copy, but the starting hash is the same.
- A plain member with `tenant:update` (for example a support role) can remove the tenant's other admins' memberships, which also deactivates their tenant accounts (TEN-019 fix).

## Root cause
Membership was built as "provision a platform operator into a customer tenant", before tenants had their own owners. It was then reused for customer owners.

## Recommended fix
Keep the current path working, and add the tenant-local one beside it:
1. **Owner and members are tenant-local accounts.**
   - Root IT assigns the first owner by **inviting an email into the tenant** (existing `internal/invite` flow, tenant-scoped, single-use, email-verified). On acceptance, create the `owner` membership and `super-admin` atomically.
   - The owner invites further members the same way.
   - No root account and no copied hash is needed.
   - `CreateByUserUUID` with a root user stays available for root IT, behind R2 (MTN-004), as the explicit "add a platform operator to this tenant" action. It no longer copies the password hash: the copy gets no password, and the operator signs in through a set-password link or federation.
2. **Root IT stops needing copies.** With R2, root IT manages a tenant from the root console. Copies are for operators who must act *inside* the tenant's console.
3. **Roles:** drop `admin` from the CHECK and the validation, migrating rows to `member`, or define it explicitly (for example "may manage members"). Make member removal owner-only, or root-IT through R2, the same as role changes.
4. **Schema:** composite FK `tenant_members (tenant_id, user_id) → users (tenant_id, user_id)` (all live rows already satisfy it, see DAT-001 notes).

Preserves: existing memberships and copied accounts, which keep working; the one-owner index; owner-only transfer; super-admin bound to ownership; TEN-009's verified-email adoption rule.

**Order:** last in the structural wave, after MTN-004 (R2) and MTN-007/MTN-009, because it changes how owners are onboarded.

## Acceptance criteria
- [ ] A regular tenant can get its first owner through an invite to an email that has no root-tenant account.
- [ ] Adding a root operator as a member no longer copies the password hash.
- [ ] `admin` is either rejected or has a documented, tested meaning.
- [ ] A non-owner member holding `tenant:update` gets 403 on member removal. Root IT through R2 and the owner succeed.
- [ ] DB rejects a `tenant_members` row whose user is in another tenant.

## Tests to add
- Service: invite-based owner assignment flips `pending` → `active` and grants `super-admin` in one transaction.
- Service: `EnsureUserInTenant` for a membership copy leaves `password` empty.
- Service: member removal by a non-owner member → 403.
- Real Postgres: cross-tenant `tenant_members` insert fails with 23503.

## Related
TEN-002, TEN-003, TEN-009, TEN-019, DAT-001, MTN-004, MTN-007, MTN-009, MTN-010, TARGET-MODEL.md §2.6.

## Fix 2026-12-03
Decision applied: owners and members are **accounts of their own tenant** (Keycloak realm admins, Cognito pool users).

**Invite flow (reuses `internal/invite`).** New `POST /tenants/{tenant_uuid}/members/invites` `{email, role}` (`tenant:update` + step-up, cross-tenant gate as the other member routes; OpenAPI + route golden updated, one added route, no guard lost). `TenantMemberService.InviteMember` authorizes, then `InviteService.SendMemberInvite` (new; `SendInvite` and it share one `send`) writes an invite with the new `invites.member_role` column. On acceptance, `authn.RegisterInvitePublic` creates the tenant-local account and, in the same transaction, calls `JoinByInvite` (injected `TenantMembershipJoiner`), which adds the membership; for `owner` it also grants `super-admin` and flips `pending` → `active` (refused if an owner already exists, rolling back the account). The pre-auth status gate admits a **pending** tenant only on `/api/v1/register/invite` (only root IT's invite token can register there), so a new tenant's first owner can join. An existing account of the tenant is added with `POST …/members` (no copy).

**No password copy.** `CreateByUserUUID` with a root-tenant user is root IT only ("add a platform operator") and `EnsureUserInTenant` no longer copies the password hash (or `password_changed_at`); the operator uses a set-password link or federation. Naming another tenant's user now answers 404 (was 403 with an existence-revealing message).

**Roles.** `admin` now means "manages members": the owner and admins invite, add and remove (non-owner) members; plain members get 403 (was: any member with `tenant:update` could remove). Role changes, transfer, rename, status and delete stay the owner's; root IT through R2 keeps every member action and alone assigns a first owner. One helper, `managesMembers`.

**Schema.** `tenant_members.user_id` FK is now `(tenant_id, user_id) → users(tenant_id, user_id)` (+ index); removed from the `unconstrainedTenantRefs` allowlist. `invites.member_role VARCHAR(20)` with CHECK.

**Tests (fail without the fix):** `TestTenantMemberService_TenantLocalMembership` (owner/admin invite, member refused, owner invite root-IT-only and only ownerless, member cannot remove/admin can, tenant user added without copy, other tenant's user 404, owner cannot add a root operator, owner invite acceptance grants super-admin and activates; the member-rule subtests failed with `managesMembers` reverted via `-overlay`), `TestUserService_EnsureUserInTenant_CopyHasNoPassword` (failed with the copy restored), `TestRegisterService_RegisterInvitePublic/membership_invite_joins_the_tenant` and `/membership_join_error_rolls_back`, `TestAuthEndpointTenantStatus_PendingAdmitsOnlyTheOwnerInvite`, `TestTenantHandler_InviteMember`; real Postgres `TestTenantMembers_MemberIsAnAccountOfTheTenant` (23503 on a cross-tenant row).

**DB (existing dev DB):**
`ALTER TABLE invites ADD COLUMN member_role VARCHAR(20), ADD CONSTRAINT chk_invites_member_role CHECK (member_role IS NULL OR member_role IN ('owner','admin','member'));`
`ALTER TABLE tenant_members DROP CONSTRAINT fk_tenant_members_user_id, ADD CONSTRAINT fk_tenant_members_user_id FOREIGN KEY (tenant_id, user_id) REFERENCES users(tenant_id, user_id) ON DELETE CASCADE; CREATE INDEX idx_tenant_members_tenant_user_fk ON tenant_members (tenant_id, user_id);` (fails if a cross-tenant member row exists; there should be none).

**Open:** no gRPC invite RPC (REST only); the console needs an invite form; existing copied operator accounts keep their old password hash until reset.
