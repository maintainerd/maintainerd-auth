# PLT-056: A burst of admin writes freezes the server: a transaction waits for a second database connection

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Reliability |
| Severity | High |
| Confidence | Confirmed (production-mode server with the default pool of 25) |
| Mode | Both |
| Component | `internal/event/write_gate.go`, `internal/oauth/service_backchannel_logout.go`, `internal/iam/service_role_policy.go`, `internal/tenant/service_member.go` |

## Summary
A request that holds a connection for its transaction asked the pool for a second one. Once every connection is held by such a request, none can finish. It is the fault of OAU-041, in four more places:
- **Events.** The write gate read the tenant's listeners and disabled types outside the transaction, under a process-wide lock. Its cache is emptied every 25 seconds, so this came back all day. Every write that emits an event takes this path: users, tenants, members, roles, policies, services.
- **Back-channel logout.** Password change and reset, account deletion, and suspending a user looked up the applications to notify on a second connection.
- **Attaching a policy to a role** and **transferring a tenant** read the user with the outer context.

## Evidence
60 `POST /roles` at once, more than 25 seconds after the last write, on a clean production-mode install:

| | Answered after 8 s | `/readyz` | Connections stuck in a transaction |
|---|---|---|---|
| Before | 0 of 60 | 503 | 25 of 25 |
| After | 60 of 60 (slowest 0.3 s) | 200 | 0 |

Before the fix the server came back only when the clients gave up. 60 password changes at once did not freeze it: the limit on concurrent password hashing kept the transactions apart.

## Acceptance criteria
- [x] No request needs a second connection while its transaction is open.
- [x] The gate caches what it read only when the caller's transaction commits, and not when the tenant was invalidated meanwhile.
- [x] An application is told that a session ended only when that is committed, and also when the account is deleted in the same transaction.
- [x] CI refuses the pattern.

## Fix 2026-12-26
- The integration suite runs on a pool of one connection, so a request that needs two fails. Before the fix twelve kinds of request hung on it.
- `TestTransactionsUseTheirOwnContext` (architecture test) refuses the outer `ctx` and `s.db` inside a transaction closure. It found the ownership transfer, which no test reaches.
- A gate read that fails now fails the write it belongs to, as any other read in that transaction does.
