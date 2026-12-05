# IAM-026: The "does this role/permission status still grant?" rule now exists twice (request auth context and OAuth user mapping)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | in-flight `internal/app/adapters_oauth.go`; `internal/server/adapters_middleware.go` |
| Standard | Internal consistency (one rule, one place) |
| Found | Re-audit 2026-11-28 |

## Summary
The in-flight change stops inactive roles and permissions from reaching the OAuth user mapping. That is correct. But it does so with a new private copy of the rule (`oauthStatusGrants`) instead of the one the request auth context already uses (`statusGrants`). Both say "empty or active grants". If one copy is changed (for example to fail closed on an empty status), the console guard and the token path will disagree about what a user holds.

## Evidence
`internal/server/adapters_middleware.go:195-197`
```go
func statusGrants(status string) bool {
	return status == "" || status == shared.StatusActive
}
```
`internal/app/adapters_oauth.go:199-204,245-247` (in-flight)
```go
if !oauthStatusGrants(role.Status) { continue }
...
if !oauthStatusGrants(rp.Permission.Status) { continue }
...
func oauthStatusGrants(status string) bool {
	return status == "" || status == shared.StatusActive
}
```

## Impact / failure scenario
No bug today. A later change to one copy makes a deactivated permission count in tokens but not in the console (or the reverse), which is the class of drift `shared.FirstUnheldElevatedPermission` was created to stop.

## Root cause
The two adapters live in different packages and the rule was never moved to `shared`.

## Recommended fix
Move the rule to one exported helper in `internal/shared` (next to `permission_tier.go`) and call it from both adapters. Preserved behaviour: empty status still grants (projections that do not select `status`), inactive still does not.

## Acceptance criteria
- [ ] One definition of the rule; both adapters call it.

## Tests to add
- `internal/shared`: table test for "", active, inactive.

## Related
IAM-003 (other in-flight IAM changes), DAT-009 (cached user context).

## Fix 2026-11-28
- New `shared.StatusGrants` (next to `permission_tier.go`); `server/adapters_middleware.go` (`statusGrants`) and `app/adapters_oauth.go` (`oauthStatusGrants`) now call it and their private copies are deleted. Behaviour unchanged: empty or active grants, anything else does not.
- Tests: `TestStatusGrants` (new; the helper did not exist before). `./internal/server` and `./internal/app` pass.

---
