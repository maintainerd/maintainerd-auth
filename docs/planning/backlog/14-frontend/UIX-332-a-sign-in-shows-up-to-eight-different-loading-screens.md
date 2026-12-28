# UIX-332: A sign-in shows up to eight different loading screens

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Medium |
| Confidence | Confirmed (reported by the owner; recorded frame by frame on v0.2.0) |
| Mode | Both |
| Component | `web/*/index.html`, `web/platform/src/lib/splash.ts`, `LoadingScreen` |

## Summary
Signing in crosses several page loads. Each showed a bare icon, then an icon with a spinner and a text, then the tenant's logo with a label and other texts, then a login card with grey placeholder bars that became the real form. The heading also had a focus ring.

## Acceptance criteria
- [x] Every full-page wait of both apps looks the same, before and after the scripts run.
- [x] A quick step shows only the page colour, no spinner.
- [x] The login, sign-up and invitation forms appear once, complete.
- [x] A dark theme does not flash white on the next page load.
- [x] Screen readers still hear what the wait is for.

## Fix 2026-12-27
- `#splash` in `index.html` is the one loading screen. `holdSplash` shows and hides it; React never re-creates it, so waits that follow each other look like one. The spinner appears after half a second.
- `public/boot.js` paints the page colour of the last theme before the first paint.
- The headings that receive focus after a step show no focus ring.
- The texts of the loading pages in the branding editor are announced to screen readers and no longer shown.

Replaces the boot tier of UIX-208.
