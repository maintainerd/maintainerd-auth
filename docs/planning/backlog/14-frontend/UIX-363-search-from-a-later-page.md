# UIX-363: Searching or filtering from a later page of a list said "No results" although there were some

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console/src/components/data-table, web/console/src/components/navigation, search queries |

## What happened
- On page 5 of any list, a new search, filter or order **kept page 5** of the new, shorter result: mostly "No results", or "41-50 of 200". Every list of the console uses the same table.
- An address with a page past the end, or the last row of a page deleted, showed an empty list with "9981-9 of 9 results"; `page=abc` asked the server for page NaN.
- `%` and `_` in a search box were wildcards in most lists: `_` found everybody, and `noah_lee` also `noahxlee`.
- The feature search (Ctrl K) knew nothing of the sign-in log, audit log, signing keys, IP restrictions, themes or message templates, and "password policy" found nothing because the page is called "Password Policies".

## Fix
A new search, filter or order starts at page 1; a page past the end becomes the last page; other values fall back. Search terms are taken literally everywhere. The feature search compares words, in any order and number, and knows those pages.

## Proof
`useServerDataTable.test.tsx`, `FeatureSearch.test.tsx`; by hand on the user and monitoring lists.

## Follow-up, found by the browser tests on GitHub
Reloading page 2 of a list went back to page 1: the search box reports its value when it appears, and that counted as a new search. The same value again is no new search now. The CSV test knows the columns that name people (DAT-031).
