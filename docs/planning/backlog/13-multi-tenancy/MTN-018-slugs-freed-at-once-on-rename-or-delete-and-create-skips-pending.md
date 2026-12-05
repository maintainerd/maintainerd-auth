# MTN-018: A renamed or deleted tenant's slug can be taken at once by a new tenant, and a tenant can be created already `active` (or `suspended`) with no owner

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `migration/001_create_tenants_table.go`, `internal/tenant/service_tenant.go` (`Create`, `Update`, `DeleteByUUID`), `internal/tenant/validation_tenant.go` |
| Standard | MTN-001 item 7 (slug changes), DNS/subdomain takeover guidance (do not re-assign a recently released name) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
**Slug reuse.** The slug is the tenant's subdomain on every surface (`{slug}.<identity host>`, `{slug}.<console host>`). `uq_tenants_name` is partial (`WHERE deleted_at IS NULL`), so:
- after a delete (soft, with data retained for 30 days), the slug is free immediately;
- after a rename, the old slug is free immediately;
- a new tenant created by root IT for a different customer can take it.

Bookmarks, links in already-sent emails, and external apps' login links to the old subdomain then land on another organisation's login page. Policy grants naming the slug are protected (IAM-015); nothing else is.

**Lifecycle.** Separately, `Create` accepts any `status` from the request. A tenant can start `active` with no owner, which skips the "pending until an owner is assigned" step, or start `suspended`.

## Evidence
- `migration/001_create_tenants_table.go:33`: `uq_tenants_name ON tenants (name) WHERE deleted_at IS NULL`.
- Rename frees the old name: `service_tenant.go:316-336` checks only the new name's availability and policy grants.
- Create takes the caller's status:
  - `validation_tenant.go:84-87` (`In(active, inactive, pending, suspended)`);
  - `service_tenant.go:224-229` (`Status: status`);
  - the comment at `:221-223` says "A tenant becomes complete only after its first owner is assigned".

## Impact
- Users of a renamed or deleted tenant follow old links to a different customer's login page. They may type credentials into it (phishing-equivalent), and password-reset links already in their mailbox now point at the wrong tenant's surface.
- An `active` tenant with no owner has an open login surface and nobody who can administer it except root IT.

## Root cause
Slug uniqueness covers live rows only. Create's status is a free request field.

## Recommended fix
1. **Tombstone released slugs.** Add a `tenant_slug_history (slug, tenant_id, released_at)` table, filled on rename and on delete. `Create` and `Update` refuse a slug released within the retention period (default the purge period, 30 days), unless it is being reclaimed by the same `tenant_id`. The purge removes old history rows.
2. **Optional:** serve an "organisation moved" page from the old slug for the original tenant during that window (Keycloak has no equivalent; this is a "better" item).
3. **Create always starts `pending`.** Ignore or reject `status` other than `pending` on `TenantCreateRequestDTO` and gRPC `CreateTenant`. The first owner (MTN-006/MTN-007 paths) moves it to `active`. Keep a root-IT option to create directly `active` only for setup/control-plane provisioning, which then assigns an owner in the same call.

Preserves: rename (TEN-005 host retarget), policy-grant slug protections (IAM-015), and the control plane's provisioning order (TEN-004 note).

## Acceptance criteria
- [ ] Creating a tenant with a slug released less than the retention period ago returns 409, unless it is the same tenant.
- [ ] `POST /tenants` with `status=active` creates a `pending` tenant, or is refused (pick one and document it).

## Tests to add
- `service_tenant_test.go`: rename A→B, then create B'=A → 409. Delete C, then create C → 409. After the window → OK.
- Real Postgres: the history table is filled on rename and on delete.

## Related
TEN-005, IAM-015, MTN-008, MTN-011.

## Fix 2026-12-03
**Slug tombstones.** New table `tenant_slug_history (slug, tenant_id, released_at)` (migration `082`, FK to `tenants` ON DELETE CASCADE, indexed). `Update` records the old slug on a rename and `DeleteByUUID` records the slug on delete (`TenantRepository.ReleaseSlug`, in the same transaction). `Create` and a rename refuse, with 409, a slug another tenant released within `SlugReservationPeriod` (`SlugReservedForOther`); the tenant that released it may take it back. **Period: 30 days**, equal to the purge period (`DefaultTenantRetentionPeriod`), so old links never reach another tenant while the old tenant's data still exists; documented in `docs/features/multi-tenancy.md` and the OpenAPI create schema. The tenant retention job deletes expired rows (a purged tenant's rows also go by cascade). No "organisation moved" page (optional item, not done).

**Create starts pending (choice: ignored, not refused).** `TenantService.Create` lost its `status` parameter and always writes `pending`; the first owner (member `Create`) flips it to `active`, unchanged. REST `status` and gRPC `CreateTenantRequest.status` are now optional and ignored (OpenAPI marks it deprecated), so existing clients keep working. No direct-active option for the control plane: it assigns an owner (`AddTenantMember role=owner`) to activate.

**Tests (fail without the fix):** `TestTenantService_SlugReservation` (create refuses a released slug; create is pending whatever was asked; rename releases the old slug; rename to another tenant's released slug refused; the releasing tenant takes it back; delete releases), `TestTenantRetentionRunner` (expects the prune). Real-Postgres: the migration runs in the integration harness (see final run); no dedicated history-table test.

**DB:** new table; on an existing dev DB run migration 082 (it is new, so the runner applies it).
