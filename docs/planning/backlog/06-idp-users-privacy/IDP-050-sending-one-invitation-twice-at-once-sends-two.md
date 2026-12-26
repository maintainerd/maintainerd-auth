# IDP-050: Sending one invitation several times at once sends several

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (production-mode server, identical requests sent at the same moment) |
| Mode | Both |
| Component | `internal/invite/repository_invite.go` |

## Summary
An address with a pending invitation is not invited again (IDP-039), but requests at the same moment each found none pending. Six at once sent three emails with three working links.

## Acceptance criteria
- [x] Eight identical requests at once send one invitation; the others answer 409.

## Fix 2026-12-26
- The lookup takes a lock on the address until the transaction ends. A unique index cannot hold the rule, because an expired invitation stops counting with time.
