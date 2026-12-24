# UIX-258: The dashboard shows Unavailable tiles and "Failed to load recent activity" to a role without tenant:read and auth_event:read

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-DSH-42) |
| Mode | Both |
| Component | `web/console/src/pages/dashboard/DashboardPage.tsx` (stat tiles), `pages/dashboard/components/RecentActivityCard.tsx`, `web/console/src/lib/access.ts` (`/dashboard` has no rule) |
| Standard | The console hides what the server would refuse (UIX-009) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
`/dashboard` is open to every signed-in user, but `GET /dashboard/summary` needs `tenant:read` and `GET /auth-events` needs `auth_event:read`. A role without them sees four tiles reading Unavailable (in red) and "Failed to load recent activity": error states for data the person was never meant to see.

## Evidence
- Case C-DSH-40: a role with only `user:read` opens `/dashboard`: the summary is answered 403 and four tiles read Unavailable.
- Case C-DSH-42: the same page also shows "Failed to load recent activity"; C-DSH-43 shows the feed answered 403.

## Impact / failure scenario
A restricted operator's first screen looks like an outage.

## Recommended fix
Hide the stat tiles without `tenant:read` and the Recent Activity card without `auth_event:read` (the lockout detail already follows `useCan`).

## Acceptance criteria
- [ ] A role without the permission sees neither the tiles nor the feed as errors.
- [ ] Case C-DSH-42 passes without `knownBug`.

## Tests to add
- Console: `DashboardPage.test.tsx` per permission set. Remove the `knownBug('UIX-258', …)` line from C-DSH-42 in `web/e2e/tests/console/dashboard/dashboard.spec.ts`.

## Fix
The dashboard asks for the summary only with `tenant:read` (`useDashboardSummary(enabled)`) and shows the tiles only then; the Recent Activity card needs `auth_event:read`. Vitest: `DashboardPage.test.tsx` per permission set; the marker is removed from C-DSH-42.
