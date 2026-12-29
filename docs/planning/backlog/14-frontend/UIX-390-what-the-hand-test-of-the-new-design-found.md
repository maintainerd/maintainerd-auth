# UIX-390: What the test by hand of the new design found

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (test by hand of v0.2.2, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

- The page of a theme was three times as wide as a phone: its two pictures kept the width of a desktop (WCAG 1.4.10).
- The windows that give a permission to a role or an application said "All permissions for this API have already been added" for an API that has none.
- After connecting an identity provider, "Try it on the sign-in page" opened a page without its button: the sign-in page lists the providers of an application only for a sign-in that the application asked for.

## Change

- The pictures take the width that is there.
- The window says that the API has no permissions yet, and where to add them.
- The link starts a sign-in to the first application that was chosen (`signInAddress.ts`).

## Tests

C-BRD-49 (Playwright); `AddRolePermissionsDialog.test.tsx`, `AddClientApiPermissionsDialog.test.tsx`, `signInAddress.test.ts`; STP-03, LOK-03, LOK-21 to LOK-23 and ZOM-01 to ZOM-04 by hand, which now include the pages of themes and every tab of every record.
