# UIX-117: The identity app is not i18n-ready: inline English strings, `ui_locales` ignored, locale-less dates

| Field | Value |
|---|---|
| Status | Open |
| Type | Enhancement |
| Severity | Low |
| Confidence | Confirmed (grep) |
| Mode | Both |
| Component | `web/identity/src/**`, `web/identity/src/hooks/useLoginPageCopy.ts`, `web/identity/src/lib/branding/loginPageContent.ts` |
| Standard | OIDC Core §3.1.2.1 `ui_locales`; Auth0 / Keycloak localized hosted pages |
| Found | Frontend audit 2026-12-03 |

## Summary
Every hosted-login page is English-only and hard-coded. Tenant-editable copy (`useLoginPageCopy`) covers a few titles; buttons, errors, validation messages (yup schemas), status pages and toasts are inline literals. `ui_locales` and the user's `language` preference (profile/settings) are ignored. Dates use bare `toLocaleString()` (`AccountDevicesPage.tsx:19`, `AccountSessionsPage.tsx:45`).

## Impact
A hosted login is the one screen every end user of every tenant sees; it cannot be offered in another language without touching ~150 files.

## Recommended fix
1. Add a light message layer (e.g. `i18next` + ICU, or Lingui) with an `en` catalog; extract strings page by page, starting with auth and protocol pages.
2. Locale resolution: `ui_locales` → user preference → tenant default → `Accept-Language`; set `<html lang>`.
3. Tenant copy overrides become per-locale keys in branding.
4. Dates and numbers through `Intl` with the resolved locale; yup messages from the catalog.
5. Error copy table from UIX-104 lives in the catalog.

## Acceptance criteria
- [ ] No user-visible literal in auth and protocol pages (lint rule `i18next/no-literal-string` or equivalent).
- [ ] `ui_locales=fr` selects `fr` when the catalog exists.

## Related
UIX-104, UIX-112.
