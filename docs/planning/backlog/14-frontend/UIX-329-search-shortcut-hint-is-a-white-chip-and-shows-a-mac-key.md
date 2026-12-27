# UIX-329: The search shortcut hint is a white chip and shows a Mac key to everyone

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design |
| Severity | Low |
| Confidence | Confirmed (owner's screenshot) |
| Mode | Both |
| Component | `web/console/src/components/navigation/FeatureSearch.tsx` |

## Summary
UIX-215 gave the hint in the top bar's search box the page's own background and text colours to reach AA contrast. On the dark bar that is a white chip, the brightest thing in the header. It also read `⌘K` on Windows and Linux, where the shortcut is Ctrl+K.

## Acceptance criteria
- [x] The hint blends into the search box in every theme and still meets AA contrast.
- [x] Apple devices show `⌘K`, the others `Ctrl K`.
- [x] The theme editor's preview shows the same hint.

## Fix 2026-12-27
- The hint is transparent and takes the search box's text colour, with a faint border of that colour. C-USR-75 scans the header's contrast.
