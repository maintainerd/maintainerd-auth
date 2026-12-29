# UIX-386: Every picture can be replaced, and the branding form shows the result

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | High |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | internal/branding, internal/client, web/console, web/identity |

## Problem

An organization could set a logo and a tab icon. The other pictures were ours for good. An uploaded logo belonged to one theme, an application had no logo of its own, and the form showed the result only after saving.

## Change

- The Images part of the branding form has every picture: logo, logo on dark backgrounds, tab icon, sign-in picture and the picture of the user card. Each takes a file or a link.
- `POST /branding/images` stores a picture (PNG, JPG, WebP or GIF up to 2 MB). The server looks at the content, not at the name, and serves it to everyone with `nosniff`, since the sign-in page and emails need it.
- An application has a logo of its own (`PUT /clients/{client_uuid}/logo`), shown in the list, on the consent page and in the connected apps. A logo that an application registered about itself (RFC 7591) never goes before the one an administrator chose.
- The form is one panel with sections beside a live preview of the sign-in page and the console.
- The company name takes the place of "Maintainerd" in the texts people see.

## Tests

`internal/branding/service_brand_image_test.go`, `internal/client/{audit,handler_client}_test.go`, `internal/oauth/service_authorize_test.go`, `web/e2e/tests/console/branding/form.spec.ts` (C-BRD-04, 05, 17, 18).
