# UIX-266: The Add Member dialog's search is never sent: the list is the first 20 users of the pool

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-83) |
| Mode | Both |
| Component | `web/console/src/services/api/users/index.ts:243-249` (`fetchMembershipCandidates` passes `params` as the axios config, not as a query string), `web/console/src/pages/tenants/details/members/AddMemberDialog.tsx` |
| Standard | A search box searches |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
`fetchMembershipCandidates` calls `get(url, params)`, whose second argument is the axios request config, so `{search, page, limit}` are ignored and `GET /users/membership-candidates` is sent with no query at all. Typing in "Search users by name or email…" re-renders the same first page (the server default of 20); the dialog also hides existing members client-side, so the rest of the pool is unreachable.

## Evidence
- Case C-TEN-83 types a username in the dialog's search: no request carries `search=`; the list keeps its 20 rows.
- `GET /api/v1/users/membership-candidates?search=<username>` answers one row when called directly, so the server side works.

## Impact / failure scenario
On a pool of more than 20 users an operator cannot add anyone who is not among the 20 newest; the search box looks like it works and does nothing.

## Recommended fix
Build the query string like the sibling calls do (`buildQuery(params)`), and add a test that the search reaches the request.

## Acceptance criteria
- [ ] Typing in the search sends `search=` and narrows the list.
- [ ] Case C-TEN-83 passes without `knownBug`; the other member cases no longer need `narrowCandidates` in `tenants.ts`.

## Tests to add
- Console: `services/api/users` test for the query string. Remove the `knownBug('UIX-266', …)` line from C-TEN-83 and the `narrowCandidates` helper in `web/e2e/tests/console/tenants/tenants.ts`.

## Fix
`fetchMembershipCandidates` builds its query string with `buildQuery`, so `search`, `page` and `limit` reach the request (the server side already worked). Vitest: `services/api/users/index.test.ts`; the marker is removed from C-TEN-83 and the `narrowCandidates` helper is replaced by typing in the dialog's search box.
