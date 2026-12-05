# OAU-029: Client-assertion jti replay guard is per-process, globally keyed, and forgets a jti before the assertion expires

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/client_assertion_replay.go`, `internal/oauth/authentication.go` (`validateAssertionClaims`) |
| Standard | RFC 7523 §3 item 7 (jti single use within validity), RFC 7521 §5.2 |

## Summary
The `private_key_jwt`/`client_secret_jwt` replay guard is an in-memory map per process (acknowledged in its comment), so each replica accepts a captured assertion once. Entries are keyed by `jti` alone (not `client_id`+`jti`), and are kept for `assertionMaxAge` (5 min) from first use, while an assertion is accepted until `exp + 30 s` with `exp` up to `now + 5 min + 30 s` — leaving up to ~60 s at the end of an assertion's life in which a replay is accepted on the same replica. A Redis-backed JTI store already exists (DPoP, logout tokens).

## Evidence
`internal/oauth/client_assertion_replay.go:11,22-31,45-56`:
```go
const assertionReplayWindow = assertionMaxAge
...
g.seen[jti] = now.Add(assertionReplayWindow)
```
`internal/oauth/authentication.go:293-306` — accepts `exp` ≤ `now + assertionMaxAge + assertionClockSkew` and until `exp + assertionClockSkew`; `:317` records the jti. Shared Redis store precedent: `internal/oauth/service_session.go:80-116` (logout tokens), `internal/platform/dpop/dpop.go:188-200`.

## Impact / failure scenario
An assertion captured from a proxy log is replayed against another replica, or on the same replica in the last minute of its validity, to obtain client_credentials tokens for a `private_key_jwt` machine client (including ecosystem control clients).

## Root cause
Replay protection was implemented as a local cache with a fixed window instead of a shared store with a TTL derived from the assertion's own expiry.

## Recommended fix
Use the shared `JTIDenylister` (Redis) with key `client_assertion:<client_id>:<jti>` and TTL `exp + skew − now`; fail closed on store errors (as logout tokens do). Keep the in-memory guard only as a fallback when no store is wired.

## Acceptance criteria
- [ ] An assertion is accepted at most once across all replicas for its entire validity.
- [ ] The same `jti` used by two different clients does not collide.

## Tests to add
- Unit test with a fake store: replay at `exp` boundary rejected; different client same jti accepted.

## Related
OAU-017 (assertion support across endpoints).

## Fix 2026-11-28
- `internal/oauth/client_assertion_replay.go`: `rememberClientAssertion` keys on `client_assertion:<client_id>:<jti>`, remembers it until `exp + skew` (the whole time the assertion is accepted), and uses the shared Redis JTI store when wired (`SetClientAssertionReplayStore`, wired in `internal/app/services.go`), failing closed on store errors. The in-memory guard stays as the fallback. The logout-token fallback keeps its old window.
- shortcut: client authentication has no request ctx, so the store call uses `context.Background()`.
- Check-then-set on Redis is not atomic (same as logout tokens); two replicas racing within milliseconds could both accept.
- Tests: `TestClientAssertionReplay_JTIIsPerClient` (failed before the fix via overlay), `TestClientAssertionReplay_SharedStore`, `TestClientAssertionReplay_LocalGuardCoversWholeValidity`.
