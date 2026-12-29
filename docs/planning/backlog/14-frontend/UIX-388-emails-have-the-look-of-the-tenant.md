# UIX-388: Emails have the logo, the name and the colour of the tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | internal/platform/email, internal/branding, web/console |

## Problem

Every email had our colour and, without a setting of its own, no logo. The page of a template showed only the code.

## Change

- Every template gets `LogoURL`, `CompanyName`, `BrandColor` and `BrandTextColor` from the active theme. The text colour is picked so it can be read on the main colour (WCAG).
- The page of a template shows the message beside its code, with sample values.
- A theme that cannot be read never stops an email: it goes out in the default look.

## Tests

`internal/platform/email/brand_test.go`, `internal/branding/service_brand_image_test.go`, `web/console/src/pages/branding/email-templates/sampleEmail.test.ts`.
