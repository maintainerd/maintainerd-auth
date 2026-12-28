# UIX-342: The console breaks in places on a phone

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Medium |
| Confidence | Confirmed (74 console pages looked at in 390 pixels, 2026-12-27) |
| Mode | Both |
| Component | `DataTable`, `ListingToolbar`, `TenantUrls`, `MembersSettings`, `SigningKeysPanel`, provider form, logo fields |

## Summary
- The menu of a list row floated in the middle, or was pushed out of sight on lists with long text.
- The filter and "new" buttons of every list had no name for a screen reader.
- "Mark compromised" covered the key's name, the logo's Upload choice was cut off, the console address was one word wide, and the members search shrank to its icon.
- The identity provider form was wider than the screen.
- The text of a switch touched the switch.

## Acceptance criteria
- [x] Nothing is covered, cut off or wider than the screen in 390 pixels.
- [x] Every button has a name at every width.
