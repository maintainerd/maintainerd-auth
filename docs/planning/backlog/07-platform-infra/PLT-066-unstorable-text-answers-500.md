# PLT-066: Text with an invisible NUL character answers "server error"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (form test, 2026-12-28) |
| Mode | Both |
| Component | `internal/platform/apperror` |

## Summary
Text pasted from a broken file can hold a NUL character, which PostgreSQL refuses. The answer was 500 and a line in the error log, on every form without a pattern of its own.

## Acceptance criteria
- [x] The answer is 400, "The text contains a character that cannot be stored". The same for a value that is too long or a number out of range that a form let through.
