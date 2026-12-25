# DAT-030: Every auth event is stored with id 0, so cursor paging stops after one page and colliding events are lost

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Audit integrity |
| Severity | High |
| Confidence | Confirmed (30 events after a test run: one distinct id, 0; `auth_events_y2026m12_pkey` violation in the CI Postgres log) |
| Mode | Both |
| Component | `internal/authevent/model_event.go` |
| Standard | NIST SP 800-92 (complete audit records); DAT-011 (stable keyset order) |
| Found | Postgres log of the Playwright job, 2026-12-25 |

## Summary
`auth_events` is partitioned, so its primary key is `(auth_event_id, created_at)`. GORM assumes auto-increment only for a single-column key. With two key columns it sent the Go zero value, and the sequence default of the column was never used.

## Impact / failure scenario
- Two events in the same microsecond collide on the key. The second insert fails and that audit row is lost.
- The cursor list orders and pages by `auth_event_id`: the next cursor was 0, which means "first page", so a client never got past page one.
- In page mode the tie-break on `auth_event_id` did nothing, so events of the same instant could repeat or be skipped between pages.

## Recommended fix
Declare `autoIncrement` on the model field.

## Acceptance criteria
- [x] Every event gets its own id from the sequence.
- [x] Events of the same instant are all stored, and a cursor walk returns each of them once.

## Tests to add
- Integration: `TestAuthEvents_GetTheirOwnID`.

## Fix 2026-12-25
The field is tagged `autoIncrement`. `AuthEvent` is the only model with a composite key. Without the tag the test fails on the key violation.

**Existing data.** Rows written before this fix keep id 0. They are readable, filterable and exportable; the cursor list returns them last, and only one page of them. No migration is added (pre-v0.2.0 databases are recreated).

## Fix 2026-12-25 (2): thirteen kinds of security event were never stored

Found by asking every documented read and every admin action on a user for a row that exists, on the real schema. `auth_events.tenant_id` is NOT NULL with a foreign key, and thirteen call sites logged an event without a tenant, so the insert failed; `Log` reported that only on the trace span. Lost were:

- account lockouts, so the dashboard's "account lockouts to date" was always 0 (that event also had no category, which a CHECK refuses);
- an admin's MFA reset, all factors or one (severity CRITICAL);
- RP-initiated, back-channel and SAML logouts;
- a withdrawn OAuth consent, a completed step-up, and linking, unlinking (self-service and admin) and signing in with an external identity through token exchange.

Each names its tenant now. `authctx.AuthUser` carries the account's home tenant for the logout paths. An event without a tenant (a sign-in naming an unknown client) is metered and not stored, and a failed insert is an ERROR log line.

A lockout is one `authn_login_lock` event per locked key, logged by the login service from the stored lockout (the process-wide `security.OnAccountLockout` hook is gone, ARC-003 row 14). The Redis limiter locks the same attempts and no longer reports a second one, and an attempt refused while locked is an `authn_login_fail`. The event still follows the tenant's `notify_user_on_lockout` setting (on by default), as before.

The `federated_identity.unlink` audit row had no tenant either, so no tenant's audit log showed it; it has the identity's now.

Tests: `TestAuthEventsNameTheirTenant` (`tests/arch`: no `AuthEventInput` without `TenantID`), `TestDocumentedReads_AnswerOnTheRealSchema` (every control-plane GET of the spec), `TestUserAdminActions_OnRelatedRows`, `TestAdminUnlock_LockedUserSignsInAtOnce`.

**Events without an address.** The same sweep over the write routes found a second cause: `ip_address` was NOT NULL, and five call sites (IAM policy changes, service policy added or removed, consent withdrawn) logged none, so an empty string reached an `inet` column and the row was refused. `Log` now takes the address and the user agent from the request when the caller names none, and stores NULL when there is no address (a background job). The column is nullable.
