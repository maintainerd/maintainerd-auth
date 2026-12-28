# UIX-366: Pop-up messages ignore the design and the dark theme

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/console/vite.config.ts`, `web/identity/vite.config.ts` |

## Summary
react-toastify 11 writes its own stylesheet into the page at run time, after the app's. Same specificity, later in the page: its font, grey text, colors, radius and shadow won over the design tokens of UIX-209, in both apps and also in the dark theme.

## Fix
Both apps build against `react-toastify/unstyled`. `main.tsx` already imports the library's stylesheet before the design package's.

## Proof
Computed styles and pictures by hand (`tools/scripts/toast.mjs`): Inter, the foreground color, 3 px radius.
