# UIX-375: Sign-in pages with the layered shield, also on a phone

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Low |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/identity |

## Problem

The sign-in pages had a plain card. The picture panel was only there on a wide window, and a phone showed nothing of it.

## Change

- The centred form stays the default. The layouts with a panel show the layered shield, and a phone shows it as a band above the form.
- An organization can replace the picture (UIX-386).

## Tests

`web/identity/src/components/layout/LoginLayout.test.tsx`; accessibility cases in `web/e2e/tests/identity`.
