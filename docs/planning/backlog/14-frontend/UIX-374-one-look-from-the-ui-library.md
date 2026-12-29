# UIX-374: One look, and it comes from maintainerd-ui

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console, web/identity, maintainerd-ui |

## Problem

Colours, corners, badges and spacing differed from page to page, and most of the look was repeated in every theme that was saved. The font was loaded only where the computer had it.

## Change

- `@maintainerd/maintainerd-ui` 0.4.0 holds the widgets, the patterns and the look. Its default **is** the look of the apps, the way Material UI has one. It knows nothing about tenants or themes.
- One blue as the main colour, flat surfaces, one set of corners, and statuses as a pill with a dot in four meanings (good, waiting, off, bad). No status is yellow.
- The font (Inter) comes with the apps, so text looks the same everywhere and nothing is loaded from another site.

## Tests

`web/platform/src/theme/theme.test.ts`, the tests of the library, and the accessibility scans of every page in `web/e2e`.
