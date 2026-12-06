# PLT-039: Signing-key rotation is manual only: no schedule, no command, and the overlap period the runbook promises is not enforced in code

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Best practice |
| Severity | Low |
| Confidence | Likely (rotation paths traced; the 7-day overlap in the runbook was not found in code) |
| Mode | Both |
| Component | `cmd/server/workers.go`, `internal/oauth/routes.go`, `internal/oauth/service_signing_key.go`, `docs/operations/operator-runbook.md` |
| Standard | NIST SP 800-57 Part 1 (cryptoperiods); ADR-0006 §3 (key rotation without downtime) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Rotation without downtime works when an operator calls `POST /oauth/signing-keys/rotate` on the console API with step-up: replicas pick the new key within a minute and JWKS keeps publishing old keys. Nothing rotates on a schedule, there is no CLI for an orchestrator, and retiring an old key is a separate manual call with no guard that every token it signed has expired.

## Evidence
- "Rotation itself is manual … nothing rotates on a timer" (`cmd/server/workers.go:89-92`).
- Rotate and retire are REST routes on `:8080` behind step-up (`internal/oauth/routes.go:297-302`).
- The runbook's overlap claim (`docs/operations/operator-runbook.md:98-111`) has no matching check in `service_signing_key.go`.

## Impact / failure scenario
Keys live until someone remembers to rotate. Retiring a key too early breaks every token it signed (up to the refresh-token lifetime for ID tokens kept by clients).

## Root cause
Rotation was built as an operator action.

## Recommended fix
- Add `SIGNING_KEY_ROTATION_DAYS` (default 0 = off). When set, the singleton worker (PLT-035 lock) rotates on schedule.
- Refuse `retire` while the key is younger than the longest access/ID token lifetime plus skew since it stopped signing, unless `force` with step-up.
- Fix the runbook to match.

## Acceptance criteria
- [ ] With rotation configured, a new key signs after the period and the old key stays in JWKS until retirement is allowed.
- [ ] An early `retire` is refused.

## Tests to add
- `internal/oauth/service_signing_key_test.go` for both rules.

## Related
PLT-017, PLT-035. ADR-0006 §3.
