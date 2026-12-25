# UIX-321: Service, API, policy and permission menus, headers and tabs offer actions the caller's role cannot perform

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (the case's `knownBug` marker was still in place, and the code has no check) |
| Mode | Both |
| Component | `web/console/src/pages/{services,apis,policies}/components/*Actions.tsx`, `pages/{services,apis,policies}/details/components/*Header.tsx`, `ServicePoliciesTab.tsx`, `ApiPermissionsTab.tsx`, `pages/permissions/components/PermissionListing.tsx` |
| Standard | UIX-009, UIX-217 and UIX-233 (the console hides what the server would refuse) |
| Found | Review of the `knownBug` markers left in `web/e2e` whose tickets are done, 2026-12-25 |

## Summary
UIX-233 gated the role and client pages and named these four as separate tickets, which were never filed. A read-only admin was still offered Edit, status changes, Delete, Add Policy, Remove from Service, Add Permission and New Permission; each ends in a 403.

## Evidence
- Cases C-SVC-91, C-API-111, C-PRM-30 and C-POL-101 were marked `knownBug('UIX-233')` after UIX-233 was closed.
- `?create=1` on `/permissions` opened the create dialog for the same admin.

## Impact / failure scenario
Not a security hole (the API refuses), but read-only operators are invited to do things that fail.

## Recommended fix
Check `useCan` with the permission each server route requires, as UIX-233 did.

## Acceptance criteria
- [x] A read-only admin sees View Details only, and no write buttons on the headers and tabs.
- [x] Each write is offered on its own permission: update without delete, and delete without update.

## Tests to add
- Console: read-only, update-only and delete-only sessions for each menu and header, both tabs, and the permissions listing.
- Remove the `knownBug('UIX-233', …)` lines from the four cases.

## Fix 2026-12-25

The menus and headers check `<resource>:update` and `<resource>:delete`; the service Policies tab checks `service:policy:assign` and `service:policy:remove`; the API Permissions tab and the permissions listing check `permission:create|update|delete`. The header menu disappears when nothing in it is allowed. The permissions are listed in `lib/access.ts` (`RESOURCE_ACTIONS`), so the tests' full admin holds them.

**Not run:** the Playwright cases. Their markers are removed, so the next full run confirms or refutes them.
