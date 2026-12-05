# MTN-020: Some admin lookups load the record from any tenant and answer 403 "not in your tenant" instead of 404, which tells a tenant admin that another tenant's id exists

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/mfa/service_mfa.go` (`AdminResetMFA`, `AdminResetMFAMethod`), `internal/event/service_management.go`, `internal/event/service_config.go`, `internal/client/service_client.go` (`GetClientAPIPermissions`) |
| Standard | OWASP ASVS V4.2.1 (IDOR: indistinguishable responses), MTN-001 item 7 (no enumeration across tenants) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
A few services look a record up by UUID across all tenants, then reject it with **403** when it belongs to another tenant, but **404** when it does not exist. A tenant admin can therefore tell whether a user UUID or event-type UUID exists somewhere else on the platform. `GetClientAPIPermissions` runs an unscoped pair lookup before the scoped client lookup, and the two misses use different 404 messages. No data is read and nothing is written. UUIDv4/v7 make blind guessing impractical, but leaked ids (logs, support tickets, webhooks) can be confirmed. Other packages already return 404 in this case (webhook subscriptions, data erasure, federation unlink).

## Evidence
- `internal/mfa/service_mfa.go:864-873`: `target, err := s.userRepo.FindByUUID(targetUserUUID)` … `return apperror.NewForbidden("target user does not belong to your tenant")`. Same at `:951-960`.
- `internal/event/service_management.go:115-122` and `internal/event/service_config.go:143-150`: `NewForbidden("event type does not belong to your tenant")`.
- `internal/client/service_client.go:2436-2466`: an unscoped `clientAPIRepo.FindByClientUUIDAndAPIUUID` runs before `clientRepo.FindByUUIDAndTenantID`.
- Correct pattern for comparison: `internal/webhook/handler_subscription.go:126-129` (404).

## Impact
Low: cross-tenant existence oracle for user and event-type UUIDs, and for client/API pairs.

## Root cause
The lookup is unscoped, and the tenant check maps to Forbidden. R3's "a scoped miss is 404" rule (TARGET-MODEL.md §2.4) is not applied consistently.

## Recommended fix
- Look up with the caller's tenant (`FindByUUIDAndTenantID`, or `TenantScope` after MTN-005), and return `NotFoundWithReason` on any miss.
- In `GetClientAPIPermissions`, resolve the client with the tenant first.

Preserves: error codes for same-tenant misses, and all authorization.

## Acceptance criteria
- [ ] The three endpoints return the same status and body for "exists in another tenant" and "does not exist".

## Tests to add
- One test per service: a foreign-tenant UUID and a random UUID give identical errors.

## Related
MTN-005 (R3), ARC-005.

## Fix 2026-12-03
Commit `28637d25`. `AdminResetMFA`, `AdminResetMFAMethod`, event route `Create` and `TenantEventTypeConfig.SetEnabled` answer another tenant's record with the same `NotFound` as a missing one (was 403 "does not belong to your tenant"). `GetClientAPIPermissions` resolves the client in the caller's tenant before the unscoped pair lookup, so a foreign pair and a missing one get the same "auth client not found".
- Preserved: same-tenant error codes and all authorization (the tenant check still refuses; only its answer changed).
- Tests (fail without the fix): `TestMFAService_AdminReset_CrossTenantRefused` (now asserts identical NotFound), `TestEventTypeLookups_CrossTenantLooksMissing` (new `internal/event/isolation_test.go`), `TestClientService_GetClientAPIPermissions/cross-tenant_client_is_not_returned` (now compares with a missing pair).
