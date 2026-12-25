# UIX-305: The identity provider Connect a client dialog lists only the first 100 clients and filters them in the browser

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Likely (read from the code; the four cases failed after the rebase onto `main`, not re-run against a stack) |
| Mode | Both |
| Component | `web/console/src/pages/identity-providers/details/components/ConnectClientDialog.tsx` (`useClients({ page: 1, limit: 100 })` and the client-side `filter`) |
| Standard | Pickers search on the server and say when more rows match than one page shows (UIX-225) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers lane) |

## Summary
UIX-225 moved the assign users, assign client roles, add API, add API permissions and connect provider dialogs to a debounced server `search` with a "Showing the first N of M" hint. The Connect a client dialog of an identity provider was not in that list. It still fetches one page of 100 clients sorted by display name and filters them in the browser. In a tenant with more than 100 clients, a client past the first page does not appear, whatever is typed in the search, and cannot be connected.

## Evidence
- C-IDP-90, C-IDP-91, C-IDP-93 and C-IDP-97 type the seeded client's name in `Search clients…` and wait for its checkbox, which never appears on a stack that holds more than 100 clients.

## Impact / failure scenario
An operator with 150 clients cannot connect the 101st to an identity provider from the console.

## Recommended fix
Send the typed text as the debounced `search` parameter, show the `moreMatches` hint when the total exceeds the page, and keep dropping the already connected clients client-side, as `ConnectProviderDialog` does.

## Acceptance criteria
- [ ] Typing in the dialog sends a `search` request; a client past the first 100 is found and connected.
- [ ] The hint shows when more clients match than are listed.
- [ ] Cases C-IDP-90, C-IDP-91, C-IDP-93 and C-IDP-97 pass without the UIX-305 `knownBug`.

## Tests to add
- Console: a component test with 100+ clients where the match is on page 2. Remove the four `knownBug` lines.
