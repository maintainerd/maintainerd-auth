# UIX-275: The audit log and sign-in log searches find nothing: the term is sent as two filters that the server ANDs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-AUD-05 and C-MON-08) |
| Mode | Both |
| Component | `web/console/src/pages/audit-log/components/AuditLogListing.tsx` (`SEARCH_FIELDS = ["resource_type","action"]`), `web/console/src/pages/log-monitoring/components/AuthEventListing.tsx` (`SEARCH_FIELDS = ["event_type","ip_address"]`), `internal/auditlog/repository_management_audit_log.go`, `internal/authevent/repository_event.go` |
| Standard | UIX-237 and UIX-232 (one `search` parameter that matches any field), fixed for the Services, APIs, permissions, policies and clients listings but not these two |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
`useServerDataTable` copies the typed term onto every search field. The audit list sends `resource_type=role&action=role` and the repository matches both by equality and ANDs them; the sign-in list sends `event_type=<t>&ip_address=<t>` and ANDs a type prefix with an address prefix. A term can match both only by accident, so the search box of both tabs never returns a row. The placeholders promise "by action or resource type" and "by type or IP".

## Evidence
- Case C-AUD-05: typing `role` in the audit search sends `…&resource_type=role&action=role` and shows "No results found" although `role.create` rows exist.
- Case C-MON-08: typing the address of a sign-in just made shows nothing; the API answers the type prefix and the address prefix correctly when sent one at a time.

## Impact / failure scenario
The only free-text control of the two log tabs is dead; the admin must use the URL or the API.

## Recommended fix
Use one `search` parameter on both endpoints, matched with OR (and a prefix/ILIKE) against action and resource type, and against event type and address, as the other listings now do; drop the per-field params from the two listings.

## Acceptance criteria
- [ ] A term finds entries by action or resource type (audit) and by event type or address (sign-in log).
- [ ] Cases C-AUD-05 and C-MON-08 pass without `knownBug`.

## Tests to add
- Go: repository tests for the `search` parameter on both lists. Console: the two listing tests as in `ServiceListing.test.tsx`.
- Remove the `knownBug('UIX-275', …)` lines from C-AUD-05 and C-MON-08.
