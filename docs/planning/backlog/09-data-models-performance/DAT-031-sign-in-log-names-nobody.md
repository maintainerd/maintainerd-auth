# DAT-031: The sign-in log did not say who signed in, and its CSV could run formulas

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/authevent, internal/user, web/console/src/pages/log-monitoring |

## What happened
- The sign-in log, its details page and its export showed the event, the address and the time, but **not the user**. The user was stored, only never shown, so the log could not answer "who was it?" (PCI DSS 10.2.2 asks for exactly that).
- A locked account was logged with the login masked and no user attached: the one event an admin has to act on named nobody.
- The CSV wrote the user agent as it came. Anybody can send `=HYPERLINK(…)` as one with a failed sign-in, and a spreadsheet runs it when an admin opens the export.
- The audit log opened with the **oldest** entry first. The details page called a successful event "Active".

## Fix
Events carry `actor` and `target` (id, name, login), also in the export; the list has a User column and the search takes an email or username. A user of another tenant stays unnamed. The lock event names the account. Export cells that start with `=`, `+`, `-`, `@`, tab or return get a leading quote (OWASP). The audit log starts with the newest entry; the badge shows the result.

## Proof
`TestAuthEventsNameTheirUsers`, `TestCSVCell`, `TestPeopleReader`, `TestAuthEventRepository_FindPaginated_SearchUsers`, `AuthEventDetailsPage.test.tsx`; by hand, CSV included.
