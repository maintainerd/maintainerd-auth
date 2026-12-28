# UIX-373: A focused role row could not be told apart with the keyboard

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console |

## Problem

The rows to pick roles, URIs and similar options (`SelectableOptionRow`) showed only a faint tint when they had the keyboard focus. Somebody who works without a mouse could not see which row the space bar would switch (WCAG 2.4.7).

## Fix

The row has the same blue ring as every other control.

## Tests

By hand: case KBD-01 of the final pass (`tools/final/f07.mjs`, all console pages with the Tab key).
