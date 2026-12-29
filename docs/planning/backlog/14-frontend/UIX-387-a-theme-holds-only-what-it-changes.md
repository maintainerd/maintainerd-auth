# UIX-387: A theme holds only what it changes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | High |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | internal/branding, web/platform, web/console |

## Problem

Every theme stored a full copy of the look, some 200 values. A better default never reached a tenant that had a theme, even one that had changed nothing.

## Change

- The default look is in maintainerd-ui. A theme stores the differences, and branding only puts them on top.
- Themes that were saved before keep the values someone chose. Values that are equal to an old default are dropped once, by migration 089, so those tenants get the new look.

## Tests

`internal/setup/seeder/015_branding_test.go`, `web/platform/src/theme/theme.test.ts`, `web/e2e/tests/console/branding/activate.spec.ts`.
