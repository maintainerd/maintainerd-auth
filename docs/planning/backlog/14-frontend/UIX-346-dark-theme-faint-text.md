# UIX-346: Small text in list cards cannot be read on a dark theme

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Accessibility |
| Severity | Medium |
| Confidence | Confirmed (axe on 74 console pages with the "dark" theme, 2026-12-27) |
| Mode | Both |
| Component | `consoleThemeVariablesFromBranding` |

## Summary
The icon and the small text of a list card ("RS256", "Added: Dec 27, 2026") are not in the theme editor, and the console then took the light theme's colours for them, whatever the active theme said: #5a6576 on #151a21, a contrast of about 3 to 1.

## Acceptance criteria
- [x] They take the active theme's icon box and muted text colours, for system and custom themes.
