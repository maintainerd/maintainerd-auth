# DAT-021: Service list pages run two COUNT queries per row, ignore their errors, and the helper's comment says the opposite

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/service_service.go` (`countsForServices`, `toServiceServiceDataResult`), `internal/iam/service_policy.go` (policy → services list), `internal/iam/repository_api.go` (`CountByServiceID`), `internal/iam/repository_service.go` (`CountPoliciesByServiceID`) |
| Standard | Query-per-row (N+1) avoidance; fail loudly on read errors |
| Found | Re-audit 2026-11-28 |

## Summary
The service list shows an API count and a policy count for each service. The helper that builds the page says it does this "in two queries rather than two per row". It actually runs two `COUNT` queries for every service on the page. Two other paths do the same and throw away the error, so a database error shows up as a count of 0.

## Evidence
`internal/iam/service_service.go:434-456`:
```go
// countsForServices resolves the API and policy counts for a whole page in two
// queries rather than two per row.
...
for i := range services {
    id := services[i].ServiceID
    apiCount, err := s.apiRepo.CountByServiceID(id, tenantID)
    ...
    policyCount, err := s.serviceRepo.CountPoliciesByServiceID(id)
```
`internal/iam/service_service.go:484-487` (single-service result) and `internal/iam/service_policy.go:302-305` (services attached to a policy):
```go
apiCount, _ := s.apiRepo.CountByServiceID(service.ServiceID, tenantID)
policyCount, _ := s.serviceRepo.CountPoliciesByServiceID(service.ServiceID)
```
The page size is capped at 100 (`internal/platform/pagination/query.go:12`), so one list call can make up to 200 extra queries.

## Impact / failure scenario
A tenant with many services opens the Services page. Each page load makes up to 201 round trips instead of 3. If one count fails (timeout, lock), the policy-services view still returns 200 with `api_count: 0` / `policy_count: 0`, which looks like real data.

## Root cause
The batching the comment describes was never written; the loop calls the single-ID count methods.

## Recommended fix
Add `CountByServiceIDs(ids []int64, tenantID int64) (map[int64]int64, error)` to the API repository (`SELECT service_id, COUNT(*) … WHERE service_id IN ? AND tenant_id = ? AND deleted_at IS NULL GROUP BY service_id`). Add the same for `service_policies` (`GROUP BY service_id`). Use both from `countsForServices` and from the policy → services list. Return errors instead of discarding them. This keeps the response shape and the counted rows the same as today, including the tenant filter on APIs.

## Acceptance criteria
- Listing N services makes a fixed number of count queries (2), whatever N is.
- A count query error makes the list endpoint fail with 500. It does not report 0.
- The `countsForServices` comment matches what the code does.

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | `countsForServices` with 3 services calls each batched count method once (mock call count) | unit | ⬜ Todo |
| 2 | Count repo error propagates from service list and policy-services list | unit | ⬜ Todo |
| 3 | Grouped counts match per-row counts on seeded data (soft-deleted APIs excluded) | integration | ⬜ Todo |

## Related
DAT-011 (other hot-path query costs), DAT-020 (repository conventions).

## Fix 2026-11-28
`APIRepository.CountByServiceIDs` and `ServiceRepository.CountPoliciesByServiceIDs` each run one `SELECT service_id, COUNT(*) … GROUP BY service_id` (API counts keep the tenant filter and soft-delete scope). The service list and the policy → services list share `serviceCounts`, and the policy path now returns count errors instead of showing 0. The single-item path keeps its deliberate "presentational, swallow" behaviour.

Tests: `TestServiceLists_CountChildrenInTwoQueries` (each batched method called once for 3 services; per-row methods fail the test; count error fails the policy list) and `TestCountGrouped_SQL`. The first failed before ("per-row count called"). The setup and iam mocks gained the two methods.
