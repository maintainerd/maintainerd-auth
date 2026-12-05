# DAT-009: The Redis user-context cache (10 min) is not invalidated on ownership transfer, API/service deletion, erasure or contact changes; one tenant's client edit flushes every tenant; and the event write gate can stay stale forever

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Data integrity · Performance |
| Severity | High |
| Confidence | Confirmed (traced in code: the mutating services contain no invalidator call; authorization reads roles from the cached context) |
| Mode | Both |
| Component | `internal/platform/cache/cache.go`, `internal/platform/middleware/user_middleware.go`, `internal/tenant/service_member.go`, `internal/iam/service_api.go`, `internal/iam/service_service.go`, `internal/user/service_account.go`, `internal/user/service_user.go`, `internal/event/write_gate.go`, `internal/webhook/service_endpoint.go` |

## Summary
Authenticated requests load `authctx.UserContext` (user, roles, permissions, tenant) from Redis under `user:{sub}:{clientIdentifier}` for 10 minutes, and `PermissionMiddleware` authorizes from it. Role and permission edits invalidate correctly, but several other writes change the same data without touching the cache. Two more problems sit on the same layer. The "invalidate" for client and IdP edits is a synchronous SCAN of every tenant's keys (`user:*`) inside the request. And the in-process event write gate keeps per-tenant state indefinitely when Redis is present, relying on a fire-and-forget pub/sub message that webhook endpoint CRUD never sends.

## Evidence
Cache key and TTL: `platform/cache/cache.go:16-24, 46-48`. A cache hit skips the DB: `platform/middleware/user_middleware.go:84-99`.
- Ownership transfer revokes the old owner's `super-admin` role (`tenant/service_member.go:421-424`). The tenant package contains no invalidator call.
- API delete soft-deletes every permission (`iam/service_api.go:431-436`), and so does service delete (`iam/service_service.go:396-410`). Neither file calls an invalidator.
- `DeleteAccount` (`user/service_account.go:752-759`) and `AnonymizeUser` (`user/service_user.go:1133-1238`) do not invalidate.
- Email and phone changes (`user/service_account.go:351, 1062`) do not invalidate. `/oauth/userinfo` returns `email` and `phone` from the cached user (`oauth/handler_userinfo.go:22, 34-39`).

Global flush: `client/service_client.go:431` and `idp/service_provider.go:141` call `InvalidateAllUsers` → `cache.go:200-224`:
```go
c.deleteByPattern(ctx, userContextPrefix+"*")
...
keys, nextCursor, err := c.rdb.Scan(ctx, cursor, pattern, scanBatchSize).Result()
if err != nil { return }
```
Write gate: per-tenant maps are reset only in TTL-only mode (`event/write_gate.go:97-104`) or on a pub/sub message (`:108-123`). `webhook/service_endpoint.go` never calls `InvalidateTenant`. On a DB error the gate caches a guess (`:173-176, 181-184`).

## Impact / failure scenario
- A demoted previous owner keeps super-admin on the management API for up to 10 minutes. Permissions of a deleted API keep authorizing for up to 10 minutes.
- An erased or deleted user's PII and roles keep being served for sessionless subjects and on `/oauth/authorize`.
- One tenant admin editing a client makes every user of every tenant miss the cache at once, a self-inflicted stampede on the heaviest query (user + identities + roles + permissions + profile preloads).
- A tenant that had no webhook when first checked keeps `hasListener=false` after one is added, so its events are silently not written to the outbox until the process restarts.

## Recommended fix
1. Make invalidation part of the write. Call the user-context invalidator (by affected user IDs or subs, collected *before* identities are deleted) from member/ownership changes, API and service deletion, account deletion, erasure, email/phone/profile updates, and tenant suspend/delete.
2. Replace pattern SCAN with a per-tenant generation number in the key (`user:{tenantID}:{gen}:{sub}:{client}`). "Invalidate tenant" is then one `INCR`, O(1) and tenant-scoped.
3. Add singleflight around the DB load on a miss.
4. Give the write gate a TTL even with Redis (for example 30 s), invalidate it from webhook endpoint CRUD, and do not cache DB-error guesses.
5. Have the invalidator return an error, and log or meter failures.

## Checklist
| # | Item (mutation → cache) | Status |
|---|---|---|
| 1 | Ownership transfer / member removal (`tenant/service_member.go:421`) → user context | ⬜ Todo |
| 2 | API delete (`iam/service_api.go:431`) and service delete (`iam/service_service.go:396`) → user context | ⬜ Todo |
| 3 | `DeleteAccount`, `AnonymizeUser`, erasure worker → user context | ⬜ Todo |
| 4 | Email / phone / profile change → user context (`/oauth/userinfo`) | ⬜ Todo |
| 5 | Tenant suspend / delete → user context | ⬜ Todo |
| 6 | Replace the `user:*` SCAN flush with tenant-scoped generations | ⬜ Todo |
| 7 | Webhook endpoint CRUD → write gate `InvalidateTenant`; TTL with Redis | ⬜ Todo |
| 8 | Email/SMS template delete → `email_tpl:` / `sms_tpl:` keys (`branding/service_email_template.go:264`, `service_sms_template.go:245`) | ⬜ Todo |
| 9 | Role and permission edits invalidate correctly (`iam/token_invalidator.go`) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Transfer ownership → the old owner's next admin call is 403 (real Redis) | integration | ⬜ Todo |
| 2 | Delete an API → a user holding its permission is denied on the next request | integration | ⬜ Todo |
| 3 | Add the first webhook to a tenant → the next event lands in the outbox | integration | ⬜ Todo |
| 4 | Unit test: every service that mutates roles, permissions, membership or user status calls the invalidator (mock assertion) | unit | ⬜ Todo |

## Related
TEN-010 (suspending a tenant does not end its sessions), IDP-019 (GDPR erasure leaves personal data behind), OAU-003 / OAU-004 (in-process signing key cache), DAT-012 (context propagation).

## Fix 2026-11-28
Done: item 2. `AuthorizationTokenInvalidator` has `InvalidateAPIChange(apiIDs...)`, which finds the roles holding any permission of those APIs (soft-deleted permissions keep their role_permissions rows) and reuses `InvalidateRoleChange`. API delete and service delete call it after commit and return 500 if it fails, as permission delete does. Wiring: `iam.SetAPIAuthzInvalidator` / `iam.SetServiceAuthzInvalidator` in `app/services.go`.

Tests: `TestDeleteInvalidatesHoldersOfRemovedPermissions` (API delete, failure path, service delete with the plucked API IDs) and `TestDBAuthorizationTokenInvalidator_InvalidateAPIChange` (SQL). They failed to build before (no invalidator hook).

Left open: items 1, 3-8 (tenant member service, user account/erasure in `internal/user` service files another fixer is editing, the `user:*` SCAN flush, write gate, template caches).

## Fix 2026-11-28 (second pass)
Commit `23a73018`.
- Item 3: already fixed by `907be7b7`. `AnonymizeUser` invalidates the identities' cached contexts, and self-service `DeleteAccount` and the erasure worker both go through it.
- Item 4: `accountService.SetCacheInvalidator` (wired to `appCache` in `app/services.go`). `VerifyEmailChange`, `ChangeUsername` and `VerifyPhone` call `InvalidateUserAll` for every distinct identity sub after the write commits. This is best-effort: the write already landed, and the TTL still bounds staleness. Test `TestAccountService_ChangeUsername_InvalidatesUserContext` (did not build before: no hook).
- Item 7: the write gate clears per-tenant state on every 25 s refresh tick even with Redis, so a writer that never publishes (webhook endpoint CRUD) is stale for at most 25 s, not forever. A DB error is logged and not cached (unknown state already means "emit"). Test `TestWriteGate_DoesNotCacheErrorsAndExpiresTenantState`.
- Item 8: email and SMS template `Delete` call `InvalidateTemplateCache`. Test `TestTemplateDelete_InvalidatesRenderCache` (miniredis; failed before).
Left:
- Items 1 and 5 (`internal/tenant`, other fixer): ownership transfer and tenant suspend/delete need the same invalidation.
- Item 6: tenant-scoped generations need the tenant in the cache key, and `Get/SetUserContext(sub, clientID)` callers do not pass it. That is a middleware-wide signature change, not started.
- Explicit `InvalidateTenant` from webhook endpoint CRUD (now bounded by the 25 s reset).

## Fix 2026-11-28 (sweep)
Re-verified on HEAD; nothing changed here. Items 1 and 5 live in `internal/tenant` (tenancy fixer). Item 6 (per-tenant cache generations) needs the tenant in the user-context cache key, and `GetUserContext/SetUserContext(sub, clientID)` callers in the auth middleware do not have it; that is a middleware-wide signature change, left out of a sweep. The 25 s write-gate reset still bounds webhook-endpoint staleness.

## Fix 2026-11-28 (sweep 3)
Items 1, 5, 6 done (commit `7209ac6b`).
- Item 6: cached user contexts now carry the generations they were written under (global, per sub, per tenant), stored in the value; `GetUserContext` compares them with one `MGET`. `InvalidateUserAll(sub)`, the new `InvalidateTenant(tenantID)` and `InvalidateAllUsers` are an `INCR` + `EXPIRE` (2 × TTL) instead of a `SCAN` over `user:*`. No caller signature changed (the tenant comes from the cached context). Client edits/connections and IdP edits now call `InvalidateTenant(tenantID)`: one tenant's edit no longer flushes every tenant. A counter that expires reads as "" again; every entry written before its last bump has expired by then (TTL 10 min < 20 min).
- Item 1: ownership transfer invalidates both the demoted and the new owner, and member removal the removed user, after commit, through `iam.AuthorizationTokenInvalidator.InvalidateUsers` (now exported: revokes user tokens and clears cached contexts, as role changes do). Wired with `tenant.SetMemberAccessInvalidator`. A failed invalidation is a 500, as for IAM role changes.
- Item 5: tenant update, suspend/reactivate and delete call `InvalidateTenant` (`tenant.SetTenantCacheInvalidator`, wired to `appCache`).
- Tests: `TestInvalidateTenant_ScopesToOneTenant`, `TestGenerationExpiryNeverRevivesAnInvalidatedEntry` (miniredis), `TestIntegration_UserContext_InvalidateTenantIsScoped` (real Redis 7: one key written, other tenant still cached), `TestTenantMemberService_OwnershipTransfer_InvalidatesBothOwners`, `TestTenantMemberService_Delete_InvalidatesRemovedMember`, `TestTenantService_SetStatus_InvalidatesTenantCache`. They do not build on HEAD (no `InvalidateTenant` / setters).
- Known limit (code comment): `SetUserContext` reads the generation at write time, so an invalidation between the middleware's DB load and its cache write is missed until the TTL; closing it needs the middleware to read the generation before loading.
