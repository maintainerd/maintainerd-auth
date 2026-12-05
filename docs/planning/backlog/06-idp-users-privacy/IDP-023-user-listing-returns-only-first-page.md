# IDP-023: Admin user listing (`GET /users`, gRPC `ListUsers`, membership candidates) can only ever return the first page, with `total = 0`

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`Get`), `internal/user/repository_user.go` (`FindPaginated`), `internal/platform/database/base_repository.go` (`PaginateKeyset`) |
| Standard | — |

## Summary
`FindPaginated` was switched to keyset pagination (`user_id < cursor`, ordered `user_id DESC`), but the service never sets `Cursor`, the API never exposes `next_cursor`, and the result no longer carries `Total`, `Page` or `TotalPages`. Every request — whatever `page` it asks for — returns the newest ≤`limit` (max 100) users and reports `total: 0, total_pages: 0`. Tenants with more users than one page cannot list, review or audit the rest from the console or gRPC (search still narrows results). The requested `sort_by` is applied *before* the forced `user_id DESC` keyset order, so sorting is also unreliable.

## Evidence
`internal/user/service_user.go:288-322` — builds `UserRepositoryGetFilter{… Page: filter.Page, Limit: filter.Limit, …}` without `Cursor`; returns `Total: result.Total, Page: result.Page, TotalPages: result.TotalPages`.
`internal/user/repository_user.go:384-403`
```go
query = query.Order(database.SanitizeOrderPrefixed("users.", filter.SortBy, filter.SortOrder, "users.created_at DESC"))
afterID := int64(0)
if filter.Cursor != nil { afterID = *filter.Cursor }
rows, nextCursor, err := database.PaginateKeyset[User](query, afterID, filter.Limit, "users.user_id", …)
...
return &PaginationResult[User]{ Data: rows, Limit: filter.Limit, NextCursor: nextCursor }, nil
```
`internal/platform/database/base_repository.go:375-378` — `Where(pk < afterID)`, `Order(pk DESC).Limit(limit+1)`.
`grep` shows no `Cursor`/`next_cursor` in `internal/user/handler_user.go` or `types.go`.

## Impact / failure scenario
User management is effectively unusable beyond 100 users per tenant (offboarding reviews, access audits, bulk operations); the console shows a single page with no pagination controls; membership candidates likewise truncated.

## Root cause
Half-finished migration from offset to keyset pagination.

## Recommended fix
Either restore offset pagination with a `COUNT(*)` (as other repositories do via `database.PaginateQuery`), or complete keyset: accept `cursor` in the DTO/proto, pass it through, return `next_cursor`, drop the user-chosen `ORDER BY` (or make the keyset compound on the sort column), and update the console.

## Acceptance criteria
- [ ] With 250 users, an admin can retrieve all 250 through the API in pages.
- [ ] Responses carry either correct `total/page/total_pages` or a working `next_cursor`.
- [ ] Requested sort order is honoured.

## Tests to add
- Repository test (integration) seeding >limit users: second page/cursor returns the next slice; totals correct.
- Handler test: `page=2` (or `cursor`) changes results.

## Related
- IDP-009 (membership candidates uses the same query).

## Fix 2026-11-28
- `userRepository.FindPaginated` (`internal/user/repository_user.go`) is back on offset pagination with a total (`database.PaginateQuery`), which is what the service, API and console already speak (`page`, `total`, `total_pages`). No caller ever sent a cursor, so the keyset version always returned page 1 with total 0. The unused `Cursor` filter field is removed. The user-chosen sort applies again, with no forced `user_id DESC` key in front.
- Found while fixing: the tenant/client filters used `DISTINCT users.*` over a JOIN, and the page count then renders as `COUNT(DISTINCT("users"."*"))`, which Postgres rejects. That would have broken every tenant-scoped listing once a count ran. They now use a semi-join (`users.user_id IN (SELECT user_identities.user_id …)`), which keeps one row per user without DISTINCT. The client filter's provider-connection joins moved into that subquery unchanged.
- Preserved: all filters (search, username/email/phone, fullname, status, role, tenant, client), the profile preload, and the sort allow-list.
- Tests (`TestUserRepository_FindPaginated`): new `page 2 is offset and totals are reported`, and `with tenant filter` now pins the plain-count/semi-join SQL. Every sub-test fails on the old code. Not run against a real Postgres.
