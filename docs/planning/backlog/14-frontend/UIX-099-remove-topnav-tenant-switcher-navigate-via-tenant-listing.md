# UIX-099: Remove the tenant switcher from the console top nav; reach other tenants through the tenant listing

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Requirement (owner) |
| Severity | Medium |
| Confidence | Confirmed (owner request 2026-12-03) |
| Mode | Console |
| Component | `web/console/src/components/navigation/TenantSwitcher.tsx` (202 lines, delete), `components/navigation/AppTopNav.tsx:12,75` (mount point), `utils/tenant.ts` (`baseConsoleHost`, `tenantConsoleUrl`, reuse), tenant listing and tenant details pages |
| Standard | Keycloak / Cognito: each realm or pool has its own console context; switching happens from the realm list, not a global dropdown |
| Found | Owner requirement 2026-12-03 |

## Summary
Owner: "Remove the tenant dropdown on the top nav. When we are on a specific tenant we don't need to see the others. To go to another tenant, go to the tenant listing and see the details there, where we can see the URL of that specific tenant."

Each tenant console is scoped to exactly one tenant (`{slug}.console…`; MTN-005 resolves one tenant per request). A switcher listing every tenant contradicts that model, and in a regular tenant's console it can also reveal that other tenants exist (MTN-020 spirit: don't leak other tenants' existence).

## Plan
1. **Remove the switcher.** Delete `TenantSwitcher.tsx` and its test. Remove its import and mount from `AppTopNav.tsx`, and keep the top nav's layout balanced: the current tenant's name stays visible as plain, non-interactive context, for example the tenant name and a "root" badge on the root tenant.
2. **Remove its data dependency.** Drop the query, store slice or selector that fetched the tenant list for the switcher, if nothing else uses it. Grep before deleting.
3. **Tenant listing** (only where the caller may see tenants: root-tenant IT holding the tenant-list permission, per MTN-004's `AuthorizeCrossTenant`). Each row links to the tenant's details page inside the current console. No direct jump.
4. **Tenant details: "Console URL".** Show the tenant's console URL built with the existing `tenantConsoleUrl(slug)` in `utils/tenant.ts`, with:
   - a copy-to-clipboard button;
   - an "Open console" action that opens it in a new tab (`rel="noopener noreferrer"`). Signing in there is a separate session on that tenant's host, by design;
   - the identity (login) URL for that tenant too, which integrators need (ECO-002 already shows the login URL on the client page; reuse the same helper and pattern).
5. **Regular tenants.** A regular tenant's console shows no tenant listing at all, and its own settings page shows its own console and login URLs.
6. **Permissions and UI gating.** The listing and details are hidden when the caller lacks permission, and the backend enforces it (`AuthorizeCrossTenant`). The UI must not rely on hiding alone.
7. **Docs.** Update any README or user docs that mention the switcher.

## Acceptance criteria
- [ ] No tenant switcher or dropdown anywhere in the console top nav. `TenantSwitcher` is deleted and nothing imports it.
- [ ] The top nav shows the current tenant's name as non-interactive context.
- [ ] Root IT can open Tenants → a tenant → see and copy its console URL and login URL, and open its console in a new tab.
- [ ] A regular tenant's console offers no way to discover other tenants.
- [ ] Tests: `AppTopNav` renders no switcher; the tenant details page renders correct URLs for a slug (using `tenantConsoleUrl`); the listing is hidden without permission.
- [ ] The console builds, type-checks and passes its tests (`npm ci`, `tsc`, `vitest`).

## Related
MTN-004 (root-IT authorizer), MTN-005 (one tenant per request), MTN-020 (no existence leaks), ECO-002 (login URL on the client page), UIX-001… (console audit).

## Fix 2026-12-04
- Removed `components/navigation/TenantSwitcher.tsx`, `components/dialog/CreateTenantDialog.tsx` (only the switcher opened it), `logoutAndRedirect`, `useTenantsList`, `fetchTenantList` and `utils/tenant.ts` (`tenantConsoleUrl` had no other caller). No dead imports remain. Tenant creation stays at `/tenants/create`.
- Top nav: the current tenant's display name as non-interactive context, with a "Root" badge on the root tenant.
- Backend: `TenantResponseDTO` gains `console_url` and `identity_url`, built with `shared.FrontendURL` (the bootstrap's own builder). Deliberate change from the ticket's `tenantConsoleUrl`: the client-side builder guessed the host from the current URL, so it was wrong for the login (identity) URL and for any deployment whose console host is not `<slug>.console.<base>`; the backend knows the configured hosts. Test `TestToTenantResponseDTO_URLs` (regular subdomain, root bare host).
- Tenant details: an "Access URLs" card (`TenantUrls`) with copy for both and "Open console" (`target=_blank`, `rel="noopener noreferrer"`).
- A tenant's own Settings: new "General" tab with its own console and login URLs and its members (so a regular tenant's owner manages members without a Tenants area).
- Docs: `web/console/docs/{feature-list,architecture,checklist}.md` no longer mention a switcher.
- Note: root IT's `/api/v1/admin/tenants/{tenant_uuid}/…` mount covers another tenant's users, clients and IAM; tenant records and members stay on `/tenants/...` (behind `AuthorizeCrossTenant`). The console reaches another tenant by opening its console, so it does not call the admin mount.
- Tests: `components/layout/PrivateLayout.test.tsx` (tenant label, no switcher; regular tenant has no Tenants item), `pages/tenants/details/components/TenantUrls.test.tsx`, `components/navigation/FeatureSearch.test.tsx` (no Tenants entry on a regular tenant).

## Fix 2026-12-26
- The owner asked for the label to go as well: the top nav shows no tenant at all (UIX-327 pull request).
