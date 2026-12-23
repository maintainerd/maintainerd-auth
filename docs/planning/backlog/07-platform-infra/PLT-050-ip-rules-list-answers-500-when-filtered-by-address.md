# PLT-050: The IP rules list answers 500 when it is filtered by ip_address, so the tab's search box never returns rows

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-SEC-228) |
| Mode | Both |
| Component | `internal/secpolicy/repository_ip_restriction_rule.go` (the `ip_address` filter on an `INET` column) |
| Standard | A listing filter returns rows or an empty page, never a 500 |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The Security › IP Restrictions search box sends its term to `ip_address` and `description` (both). The `ip_address` condition is applied to an `INET` column as text, and Postgres rejects it, so `GET /ip-restriction-rules?ip_address=…` answers 500 "Failed to get IP restriction rules". Filtering on `description`, `type` or `status` alone works.

## Evidence
- `GET /api/v1/ip-restriction-rules?page=1&limit=5&ip_address=203.0.113.201` → 500; with `&description=x` → 200.
- Case C-SEC-228: type an address or any word in the tab's search box → the list errors instead of narrowing.

## Impact / failure scenario
The only way to find a rule among many is broken; operators scroll.

## Recommended fix
Compare `ip_address::text ILIKE ?` (or `host(ip_address)`), or cast the term with `?::inet` for an exact match, and keep the description condition OR-ed with it.

## Acceptance criteria
- [x] The `ip_address` filter answers 200 with the matching rules.
- [x] Case C-SEC-228 passes without `knownBug`, and `rulesWithAddress` in `tests/console/security/security.ts` can use the filter again.

## Tests to add
- Go: repository test for the `ip_address` filter.
- Remove the `knownBug('PLT-050', …)` line from `web/e2e/tests/console/security/ip-rules.spec.ts`.
