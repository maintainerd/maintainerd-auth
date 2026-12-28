# UIX-344: The console can go round in a circle after the admin step

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (C-SET-30, 2026-12-27) |
| Mode | Both |
| Component | `detectSetupRoute` |

## Summary
Found by an existing browser test after UIX-333. When the first admin exists but setup is not marked complete (a failure between the two), the wizard sends the visitor to the console, and the console sent them back to the wizard, for ever. The console now leaves a visitor at the sign-in page once an admin exists.

## Acceptance criteria
- [x] With an admin, `/setup/admin` ends at the sign-in page.
