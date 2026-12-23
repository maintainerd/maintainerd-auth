# UIX-232: The clients search finds a client only when both its name and its display name contain the term

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-193) |
| Mode | Both |
| Component | `web/console/src/pages/clients/components/ClientListing.tsx:13` (`SEARCH_FIELDS = ["name", "display_name"]`), `web/console/src/components/data-table/useServerDataTable.ts` (the term goes on every search field), `internal/client/types.go:264-276` (`ClientFilterDTO`, filters are ANDed) |
| Standard | A search box that says "by name or display name" matches either (users and roles use one `search` parameter) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
The listing sends the typed term as `name=<term>&display_name=<term>`. The server applies both filters, so a row matches only when its name AND its display name contain the term. Typing the exact name of a client whose display name is worded differently finds nothing: `auth-console` ("Maintainerd Auth Console") is not found by `auth-console`, nor by `Maintainerd Auth Console`.

## Evidence
- Case C-CLI-193 creates a client named `qa-named-<hex>` with the display name `Medlexer Public Portal` and searches its name: no row.
- Cases C-CLI-52 and C-CLI-173 have to search `auth`, the one word both fields of the built-in client share, to reach it.

## Impact / failure scenario
Operators cannot find a client by the name they gave it, and conclude it was not created (or create a duplicate, which the name check then refuses).

## Recommended fix
Send one `search` parameter that the server matches against name OR display name (as the users and roles listings do), or have the filter treat the two fields as an OR.

## Acceptance criteria
- [ ] Typing a client's name, or a fragment of its display name, finds it.
- [ ] Case C-CLI-193 passes without `knownBug`; cases C-CLI-52 and C-CLI-173 can search by name.

## Tests to add
- Go: a repository test for the OR filter. Console: a listing test with different name and display name.
- Remove the `knownBug('UIX-232', …)` line from case C-CLI-193 and simplify `openSystemClientRow`.
