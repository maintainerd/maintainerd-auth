# UIX-378: The page of a user shows who it is beside everything else

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

Who the user is disappeared as soon as another tab was opened, and what mattered (is the account safe, when was it last used) was spread over the tabs.

## Change

An ID card stays beside every tab, with the picture, the name and the status. The overview answers the usual questions first. Only this page has the card: other pages have the form that fits their purpose.

## Tests

`web/console/src/pages/users/details/UserDetailsPage.test.tsx`, `web/e2e/tests/console/users`.
