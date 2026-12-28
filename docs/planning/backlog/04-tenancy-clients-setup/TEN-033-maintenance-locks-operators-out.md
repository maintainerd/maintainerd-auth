# TEN-033: Maintenance mode locks the operators out and hides its message

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test in a second and in the root tenant, 2026-12-28) |
| Mode | Both |
| Component | maintenance and rate-limit middleware, hosted login |

## Summary
The guide says that operators can always reach the console to lift a maintenance. They could not: the hosted login lives on the identity host, which counted as "not the console", and the steps after the password (session check, authorize) knew no exception at all. An owner whose session ended could not sign in to switch the maintenance off. In the root tenant that is the whole installation, and only the database helps.

A request limit set too tight (one request an hour is accepted) did the same.

Beside it: nobody saw the maintenance message. The page said "We're unable to connect to our servers right now", and its "Try again" reloaded that page for ever, also after the maintenance.

## Acceptance criteria
- [x] A sign-in to the console passes on the identity host; naming another client beside the console opens nothing.
- [x] Whoever holds `tenant-setting:update` passes the maintenance and the tenant's own request limit. The platform's limits hold for everybody.
- [x] The page shows the tenant's message as plain text, the end when one is scheduled, and "Try again" returns to the page that was refused.
- [x] By hand, in both tenants: maintenance on, owner signs out and in, switches it off, a waiting visitor gets back in.
