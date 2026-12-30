# UIX-391: Sizes that differ from page to page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (113 pages measured at three window sizes, 2026-12-30) |
| Mode | Both |
| Component | web/console, web/identity, maintainerd-ui |

## Problem

- A page with eight tabs or more had smaller tab text: 13px on a user and on Security, beside 14.9px elsewhere.
- Page titles came in five sizes, from 17 to 25.5px.
- Tables cut names although the next columns were half empty ("Maintainerd Auth Ide…").
- On 11 of 18 lists the hint in the search box did not fit in the box.
- Fields had text of 14.9px on a phone. Safari on an iPhone zooms in on a field below 16px, and stays zoomed in.
- The line under the logo was 11px, the keyboard hint in the search box 10px.
- "Page not found" was wider than every other page, and the star of a required field stood apart from its label in forms with a list to choose from.
- The page of a user at a window of about 1060px broke "Password" into single letters, because the button beside it kept its width.

## Change

- maintainerd-ui 0.4.1: tabs keep one text size and stand closer together from eight on; below 1440px those lose their icons. Fields have at least 16px on a touch screen. `PageHead` and `Wizard` have the title size of the other pages.
- The console has one title size (`text-xl`). The larger one stays for sign-in, setup and account pages.
- The first column takes the room of a wide window, and on a phone a long name takes a second line.
- The search box is wider, and three hints are shorter. The tabs on Security have short names; the pages behind them keep the full ones.

## Tests

SIZ-01 to SIZ-06 by hand; `tests/css-contract.test.ts` in maintainerd-ui.
