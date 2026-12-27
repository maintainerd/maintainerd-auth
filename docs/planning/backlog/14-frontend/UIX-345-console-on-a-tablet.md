# UIX-345: Console lists run off the screen on a tablet

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Medium |
| Confidence | Confirmed (74 console pages looked at in 820 pixels, 2026-12-27) |
| Mode | Both |
| Component | `ListingToolbar`, `PrivateLayout`, `AppTopNav`, `FeatureSearch`, `CreateMenu` |

## Summary
Between a phone and a desktop the menu took a third of the screen. The "Columns" and "New" buttons of 20 lists were pushed past the right edge, and the name in the top bar was cut off. On a phone there was no way to search for a page.

## Acceptance criteria
- [x] No page is wider than the screen at 820 pixels.
- [x] The menu starts closed on a tablet and opens with its button.
- [x] The search is an icon in the top bar of a phone.
