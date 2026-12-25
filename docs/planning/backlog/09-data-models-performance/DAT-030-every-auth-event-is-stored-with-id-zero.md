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
