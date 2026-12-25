# UIX-263: The Create Tenant form offers a Status the server ignores: every new tenant is created pending

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-02) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/form/TenantAddOrUpdateForm.tsx` (Status select on create), `internal/tenant/service_tenant.go:282-283` (create forces `pending`) |
| Standard | A control either works or is not offered |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The create form has a required Status select (Active by default). `POST /tenants` accepts the field "for compatibility and ignored": a tenant is always created pending and becomes active when its first owner is assigned (MTN-018). The person who picks Inactive or Active gets a pending tenant and a success toast.

## Evidence
- Case C-TEN-02 chooses Inactive on `/tenants/create`, creates the tenant and reads it back: `status` is `pending`.
- `operator.tenant()` in the QA harness sends `status: 'active'` for the same reason and also gets a pending tenant.

## Impact / failure scenario
An operator who creates a tenant as Inactive to keep it dark (or as Active to use it at once) gets neither: the tenant is pending, and the listing shows a status nobody chose.

## Recommended fix
Remove the Status select from the create form (keep it on edit, where it is disabled) and tell the person the tenant starts pending until it has an owner; or make the server honour the field. Prefer removing the control: MTN-018 decided the lifecycle.

## Acceptance criteria
- [ ] The create form offers no Status the server will ignore, and says the tenant starts pending.
- [ ] Case C-TEN-02 passes without `knownBug` (rewritten to the new behaviour).

## Tests to add
- Console: `TenantAddOrUpdateForm.test.tsx` for the create form without a Status field. Remove the `knownBug('UIX-263', …)` line from C-TEN-02 in `web/e2e/tests/console/tenants/create.spec.ts`.

## Fix
The create form no longer offers a Status (a tenant is created pending, MTN-018) and says the tenant starts pending until its first owner is assigned; the select stays on edit, disabled. Vitest: `TenantAddOrUpdateForm.test.tsx`; C-TEN-02 is rewritten to the new behaviour and the marker is removed.
