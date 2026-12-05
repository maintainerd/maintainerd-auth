# IDP-019: GDPR erasure leaves personal data behind — admin-deleted users can never be erased, several PII columns/tables are skipped, and the worker can strand requests

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`AnonymizeUser`, `DeleteByUUID`), `internal/user/handler_data_erasure.go`, `internal/user/repository_data_erasure_request.go` |
| Standard | GDPR Art. 17 (erasure), Art. 5(1)(e) (storage limitation), Art. 25 (privacy by design) |

## Summary
`AnonymizeUser` scrubs the core identity well (identities, MFA factors, devices, OTPs, sessions, refresh credentials), but: (1) admin "delete user" only soft-deletes the row and keeps email, username, phone, password hash, profile and all MFA secrets indefinitely, and such users can never be erased afterwards — the erasure endpoint 404s on soft-deleted users and the anonymizer's GORM updates are soft-delete-scoped; (2) several PII-bearing columns and tables are not touched, contrary to the code comment that claims audit tables hold "only integer user-id FKs (no PII)"; (3) request processing has no claim/lease, so a crash leaves a request `in_progress` forever and blocks new requests.

## Evidence
1. Soft-delete keeps everything except identities/sessions: `internal/user/service_user.go:1058-1090` (deletes `user_identities`, revokes sessions + refresh credentials, then `DeleteByUUID` → soft delete; MFA tables, profiles, devices, OTPs untouched). Erasure entry point uses the soft-delete-scoped lookup: `internal/user/handler_data_erasure.go:92-96` (`h.userRepo.FindByUUID(userUUID)` → 404 for deleted users). `AnonymizeUser` uses `tx.Model(&User{})` / `tx.Model(&Profile{})` (`service_user.go:1143, 1157`); both models carry `gorm.DeletedAt` (`model_user.go:43`, `model_profile.go:32`), so GORM appends `deleted_at IS NULL` and soft-deleted rows are skipped.
2. Not scrubbed by `AnonymizeUser` (`service_user.go:1143-1225`): `users.metadata`, `users.external_id`, `users.last_login_at`; `profiles.birthdate`, `gender`, `metadata`; `account_link_requests.provider_email/provider_claims/ip_address` (migration 048:20-24); `invites.invited_email` (migration 053:17); `user_lockouts.identifier/ip_address` (migration 044:12, 26); `auth_events.ip_address/user_agent/description/metadata` (migration 060:24-37; descriptions embed usernames, e.g. `service_user.go:553` "User created: %s"); `management_audit_log.changes/ip_address` (migration 057:20-21; CreateUser logs the created user). The comment at `service_user.go:1130-1132` asserting no PII in these tables is incorrect (auth events do have a retention purge in `internal/authevent/service_retention.go`, which bounds but does not erase).
3. `repository_data_erasure_request.go:66-95` — `FindDueForProcessing` selects only `status='pending'`; `MarkInProgress` is an unconditional update (no `WHERE status='pending'`, no row lock), so concurrent workers may both process and a crash between `MarkInProgress` and `MarkCompleted` strands the request.
4. Admin erasure (`handler_data_erasure.go:85-130`) has no tenant-owner guard (unlike `DeleteByUUID`, `service_user.go:1032-1053`), no notification to the data subject and no cancel/reject API.

## Impact / failure scenario
Data subjects whose accounts were deleted by an admin retain full PII (and password hash / TOTP secrets / backup codes) with no erasure path; "completed" erasures still leave emails/IPs in link requests, audit payloads and event descriptions; the documented guarantee is not met. A crash can block a subject's erasure indefinitely.

## Root cause
Erasure was implemented as a cascade over the tables known at the time, with no inventory of PII columns and no handling of the soft-deleted lifecycle state.

## Recommended fix
1. Make admin delete call the anonymizer (or schedule erasure) instead of retaining PII; allow erasure requests for soft-deleted users (`Unscoped()` lookups) and use `tx.Unscoped()` in `AnonymizeUser`.
2. Extend the cascade: scrub `users.metadata/external_id/last_login_at`, `profiles.birthdate/gender/metadata`, `account_link_requests` (delete), `invites` by email, `user_lockouts` (and verify refresh-credential IP/UA columns, not reviewed here); pseudonymize audit/event rows (replace IP with truncated/hashed value, strip usernames from descriptions, remove `changes` PII) or document the legal basis and retention for keeping them; fix the comment.
3. Claim requests atomically (`UPDATE … SET status='in_progress', started_at=now() WHERE id=? AND status='pending'` with RowsAffected check, or `FOR UPDATE SKIP LOCKED`) and re-queue `in_progress` rows older than a lease timeout.
4. Add an owner guard and subject notification to admin erasure.
5. Maintain a PII inventory test: every column tagged PII must be handled by the cascade.

## Acceptance criteria
- [ ] After erasure (including of a previously admin-deleted user) no table contains the subject's email, phone, username, names, birthdate, IPs or upstream subjects/claims, except where a documented retention exception applies.
- [ ] Erasure requests cannot be stranded or processed twice.
- [ ] Admin cannot erase the tenant owner.

## Tests to add
- Integration test seeding every PII table for a user, running erasure, asserting scrubbed values (including a soft-deleted user).
- Repository test for atomic claim / lease recovery.

## Related
- DAT-002 (area 09) — admin delete currently fails for users with live sessions (`revoked_reason='user_deleted'` violates a CHECK), so today the soft-delete branch described here is reached only for users without un-revoked sessions.
- IDP-020 (self-service deletion broken), IDP-021 (export incomplete).
- Area 07 (platform) — audit-log immutability triggers vs. pseudonymization.

## Re-audit 2026-11-28
Re-confirmed. Two small additions: `AnonymizeUser` does not invalidate the user-context cache (admin delete does, `internal/user/service_user.go:1053`), and the erasure worker never changes `users.status` (`internal/user/service_data_erasure.go:135-146`), so erased accounts stay `active` in admin lists.

## Fix 2026-11-28
Scope: the two re-audit items only.
- `AnonymizeUser` (`internal/user/service_user.go`) now sets `users.status = 'inactive'` in the same update that scrubs the row, so erased accounts no longer list as active. It also reads the user's identity subs inside the transaction (before `user_identities` is deleted) and calls `invalidateUserCache` after commit, as admin delete does. A cached user context can no longer keep an erased account working until the cache TTL. Both the erasure worker and self-service deletion go through `AnonymizeUser`, so both get this.
- Preserved: the rest of the cascade is unchanged, and the change to `service_user.go` is limited to these lines.
- Test: `TestUserService_AnonymizeUser_DeactivatesAndDropsCachedContext` (`internal/user/service_user_anonymize_test.go`) fails with the fix reverted.
- Still open (original ticket): erasure of admin soft-deleted users (`Unscoped`), the missing PII columns/tables, the atomic claim/lease for requests, and an owner guard and notification on admin erasure.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 3, branch `worktree-agent-a0cc963cf0d85887d`, commit `959e9461`).** `DataErasureRequestRepository.MarkInProgress` is a compare-and-set: it flips only a `pending` row, or an `in_progress` row whose `started_at` is older than the 30-minute lease, and returns the rows changed. The worker skips a request it did not win. `FindDueForProcessing` also returns lease-expired `in_progress` rows, so a crash mid-run no longer strands the request (and with it every new request for that user).
**Test** (fails without the fix): `TestDataErasureService_ProcessPendingErasureRequests/a_request_claimed_elsewhere_is_skipped`.
**Left open.** Erasure of admin soft-deleted users (`Unscoped`), the extra PII columns/tables (users.metadata/external_id/last_login_at, profiles birthdate/gender/metadata, account_link_requests, invites, user_lockouts, audit/event pseudonymisation), the owner guard and the subject notification.

## Fix 2026-11-28 (sweep 4)
- `AnonymizeUser` updates `users` and `profiles` **unscoped**, so an account an admin soft-deleted (and its soft-deleted profiles) is erased too. It also clears `users.metadata`, `external_id`, `last_login_at`, `profiles.birthdate`, `gender`, `metadata`, and deletes the user's `account_link_requests` and `user_lockouts` rows.
- Owner guard on admin erasure: done under IDP-005 (`RequestAdmin` runs `assertCanManageUser`).
- Test: `TestUserService_AnonymizeUser_DeactivatesAndDropsCachedContext` now pins the unscoped updates and the new columns (fails with `Unscoped()` removed — checked).
- Left open: pseudonymising `auth_events`/`management_audit_log`/`integration_event_outbox` actor references, notifying the subject, and creating an erasure request for a user that is already soft-deleted (`RequestAdmin` looks the user up scoped, so it answers 404).

## Fix 2026-12-03
- **Audit-trail pseudonymisation** (`pseudonymiseAuditTrail`, called inside the `AnonymizeUser` transaction, so erasure worker and self-deletion both get it). Every audit row is kept (GDPR Art. 17(3)(b)/(e), Art. 4(5)): the rows still show what happened, but no longer who.
  - `auth_events`: on rows the user acted in, `ip_address` becomes `0.0.0.0` (the column is NOT NULL) and `user_agent` is cleared. On rows where they are actor or target, their username, email and phone are replaced by `[erased]` in `description`, `error_reason` and `metadata`.
  - `management_audit_log`: their own IP/UA cleared; identifiers scrubbed in `changes`/`error_message` on rows they acted in or that are about them (`resource_type='user'`, `resource_uuid`).
  - `security_settings_audit`: IP/UA cleared on rows they created. `integration_event_outbox`: identifiers scrubbed in `payload` of rows they acted in or that are about them.
  - Matching is whole-identifier and case-insensitive (PostgreSQL lookarounds), so `erin.v` does not touch `erin.vance`. Other people's network data (for example, the admin who acted on the user) is not touched. `actor_user_id`/`target_user_id` stay; they now point at the anonymised account.
  - Immutability triggers: `protect_auth_events_immutable` and `prevent_management_audit_log_mutation` (migrations 060/057) allow UPDATE under the transaction-local setting `'erasure'`. The setting is reset at the end of the transaction, and the test checks that the triggers are back in force.
- **Soft-deleted accounts:** `RequestAdmin` looks the target up with the new `UserRepository.FindByUUIDIncludingDeleted`, so erasure can be requested for an account an admin already deleted (it used to answer 404).
- **Subject notice:** an admin-requested erasure emails the subject (`email.NoticeErasureRequested`, via `SendSecurityNotice`; `dataErasureService.SetMailer` is wired in `internal/app`). Self-requests send nothing.
- DB (existing dev DB): re-create the two trigger functions with `IN ('tenant_delete', 'erasure')` in the UPDATE branch (run the function bodies from 057/060).
- Tests: `TestAnonymizeUser_PseudonymisesTheAuditTrail` (integration, real Postgres: rows kept, own IP/UA cleared, identifiers replaced, admin IP and unrelated rows untouched, trigger restored), `TestUserService_AnonymizeUser_DeactivatesAndDropsCachedContext` (updated for the new statements), `TestDataErasureHandler_RequestAdmin_SoftDeletedUser`, `TestDataErasureService_RequestErasure/an_admin_request_emails_the_subject;_a_self_request_does_not`.
- Left as is: failed-login `auth_events` rows with no actor/target id that mention the email in free text are not found (finding them would need a full-text scan of the tenant's events).
