# DAT-010: Seven tables grow without bound — audit/history tables have no retention job, and `user_lockouts` / `account_link_requests` keep one row per attacker-chosen identifier or link attempt forever

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Data integrity (privacy) |
| Severity | Medium |
| Confidence | Confirmed (traced in code: no delete path exists for these tables outside the tenant purge) |
| Mode | Both |
| Component | `management_audit_log`, `oauth_token_exchanges`, `policy_version_history`, `security_settings_audit`, `account_link_requests`, `user_lockouts`, `webhook_delivery_history`; `internal/oauth/cleanup_runner.go`, `internal/event/retention_runner.go`, `internal/authevent/service_retention.go` |

## Summary
`auth_events`, the outbox and successful webhook deliveries have retention. The rest of the append-only and attempt-tracking tables do not. The `management_audit_log` trigger even has a `'retention'` exemption, but nothing ever sets it. `user_lockouts` records a row for every distinct identifier anyone types at login (existing user or not), and the cleanup only resets counters. `account_link_requests` are only flipped to `expired`, and they keep the upstream email and full claim set (PII).

## Evidence
- `057_create_management_audit_log_table.go:49-51` allows DELETE for `'retention'`. A repo-wide search for `allow_management_audit_log_delete` finds only `tenant/retention.go:60` (`'tenant_delete'`).
- `071_create_oauth_token_exchanges_table.go:30-39` and `010_create_policy_version_history_table.go:25-34`: triggers block every DELETE, so no retention is even possible (see DAT-006).
- `security_settings_audit` (migration 056): no delete path anywhere.
- `authn/repository_user_lockout.go:66-68` seeds a row per `(tenant, identifier)` via `ON CONFLICT DO NOTHING`. `ResetExpiredLockouts` (`:173-181`) only zeroes counters. The identifier is the raw typed value (`authn/service_login.go:327`).
- `authn/repository_account_link_request.go:61-65` `ExpireStale` updates `status`. `048_create_account_link_requests_table.go:20-21` holds `provider_email` and `provider_claims JSONB`.
- `webhook/repository_delivery_history.go:117-119` purges only `final_status IN ('success','dead_letter')`. `failed` and stale `pending` rows stay.

## Impact / failure scenario
A credential-stuffing run with 10 million random usernames leaves 10 million `user_lockouts` rows (plus the unique index), and the table never shrinks. Audit and history tables grow linearly with admin activity and token exchange traffic. Their indexes (including a GIN on `management_audit_log.changes`) grow with them, and list queries that use OFFSET/COUNT slow down accordingly. Expired link requests keep third-party PII indefinitely, contrary to data-minimisation.

## Recommended fix
1. Add retention for `management_audit_log`, `security_settings_audit`, `oauth_token_exchanges` and `policy_version_history`. Use per-tenant `audit_config.retention_days` with a floor, batched deletes under the sanctioned GUC, and add the GUC exemption to the two triggers that lack it. Consider monthly partitioning for `management_audit_log` like `auth_events`.
2. Delete `user_lockouts` rows that are unlocked and whose `last_failed_at` is older than the observation window (index `(last_failed_at)`). Normalise the identifier (case-fold) before keying.
3. Hard-delete `account_link_requests` some days after `expires_at`, or null `provider_claims` / `provider_email` on expiry.
4. Purge `failed` and abandoned `pending` deliveries after the delivery-history retention.
5. Run all of this from one documented retention registry, so each new table declares its policy.

## Checklist
| # | Item (table → retention) | Status |
|---|---|---|
| 1 | `management_audit_log` | ⬜ Todo |
| 2 | `security_settings_audit` | ⬜ Todo |
| 3 | `oauth_token_exchanges` | ⬜ Todo |
| 4 | `policy_version_history` (keep last N versions, or time-based) | ⬜ Todo |
| 5 | `user_lockouts` stale rows | ⬜ Todo |
| 6 | `account_link_requests` expired rows / PII | ⬜ Todo |
| 7 | `webhook_delivery_history` `failed` / stale `pending` | ⬜ Todo |
| 8 | `auth_events`, outbox (published), delivery history (success/dead_letter), user password history (`PruneExcess`) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Retention job deletes audit rows older than the tenant's retention and keeps newer ones | integration | ⬜ Todo |
| 2 | 1,000 failed logins for random identifiers → rows removed after the window | integration | ⬜ Todo |

## Related
DAT-006, DAT-008, DAT-011, PLT-009 (partition drop ignores tenant retention), AUN-013 (lockout keyed on identifier as typed), AUN-009 (account-link confirmation value unhashed), IDP-019 (GDPR erasure leaves personal data behind).

## Fix 2026-11-28 (second pass)
Commit `e9d590dc`.
- Items 1-4: new `internal/auditlog/retention.go`. `historyTables` is the retention registry for append-only history tables (`management_audit_log`, `security_settings_audit`, `oauth_token_exchanges`, `policy_version_history`), and its comment says where the other jobs live. `PurgeExpiredHistory` deletes rows older than the tenant's `audit_config.retention_days` (default 365, floor 1 day, non-numeric values fall back to the default), in batches of 10,000, one short transaction per batch, setting the table's trigger GUC to `'retention'`. `StartHistoryRetentionRunner` runs it daily, started from `cmd/server/workers.go`. Migrations 010 and 071: the immutability triggers allow `DELETE` (only DELETE) when the GUC is `'retention'`. Rows with NULL tenant use the default.
- Item 5: `UserLockoutRepository.DeleteStale(before)` deletes rows that are not locked, have no running timed lock, and were last written 30 days ago or more. Permanent locks stay. New partial index `idx_user_lockouts_stale (updated_at) WHERE locked = false` (migration 044). Identifier case-folding is AUN-013/PLT-016.
- Item 6: `AccountLinkRequestRepository.DeleteExpired(before)` hard-deletes requests 7 days after `expires_at`, whatever their status (the upstream email and claims go with them).
- Item 7: `DeleteOlderThan` on delivery history purges every status (`failed` and abandoned `pending` too) in batches.
Tests: `TestPurgeExpiredHistory_RealDB` (real Postgres: a 30-day tenant loses its 60-day rows in all four tables, a tenant without settings keeps them, and an UPDATE under the exemption is still refused; it fails on the old 010/071 triggers with "oauth_token_exchanges rows are immutable"), `TestUserLockoutRepository_DeleteStale`, `TestAccountLinkRequestRepository_DeleteExpired`, `TestDeliveryHistory_DeleteOlderThan_AllStatusesInBatches` (failed before).
Not done: monthly partitioning of `management_audit_log` (optional in the ticket).
Existing dev DB: recreate it (trigger functions in 010/071 and the 044 index changed).
