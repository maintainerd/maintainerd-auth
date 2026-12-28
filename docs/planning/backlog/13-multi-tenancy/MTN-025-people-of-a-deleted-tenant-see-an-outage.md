# MTN-025: People of a deleted tenant are told the service is down

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Multi-tenant |
| Component | `internal/platform/middleware/deleted_client.go`, `web/console/src/app/boot.ts`, `web/identity/src/app/boot.ts` |

## Summary
A tenant was deleted while its owner worked in its console:

- the next click answered "token is not valid for the management API" and the page stayed as it was;
- a reload said "Service unavailable. This is usually temporary", because even the public tenant lookup refused the old session cookie;
- the same words met everybody who opened the address of a deleted tenant, or mistyped one.

The delete dialog said the data was deleted permanently. It is kept for 30 days first.

## Fix
- A valid token whose client no longer exists counts as no token (`withoutDeletedClientToken`): protected routes answer 401 and the public ones work. A failed lookup is not a deleted client, and a client that exists but may not enter is refused as before.
- Both apps tell "no tenant has this address" (404) from an outage: "Nothing here at this address".
- The dialog says what happens: it stops at once, the data is erased after 30 days, the name is reserved until then.

## Proof
`TestGates_TokenOfADeletedClientIsNoToken`, `TestClientService_IsDeletedClient`, boot tests of both apps; by hand with three throwaway tenants (`tools/scripts/ten1.mjs` to `ten5.mjs`), one of them aged past 30 days: no row was left in any table.
