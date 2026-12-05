# UIX-117: The identity app is not i18n-ready: inline English strings, `ui_locales` ignored, locale-less dates

| Field | Value |
|---|---|
| Status | ✅ Done |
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

## Fix 2026-12-05
- **Message layer (same as the console, UIX-018).** `i18next` 27.2.2 + `react-i18next` 18.0.3 + `i18next-icu` 2.7.1 (peer `intl-messageformat` 12.2.0); `src/i18n/index.ts`, typed `en` catalog in `src/i18n/locales/en/<area>.json` (`account`, `common`, `components`, `errors`, `login`, `loginPages`, `mfa`, `oauth`, `password`, `register`, `status`, `validation`), keys `<area>.<screen>.<element>`. Every page — auth and protocol pages first, then account, MFA, status and deletion pages — shared components, services, store errors and toasts read from it; yup messages use `lazyT`. The `errorCopy` table (UIX-104) is `errors.codes.*`. English copy and layout are unchanged.
- **Locale resolution** (`src/i18n/locale.ts`, `src/i18n/useLocaleSync.ts`, called from `AppBootstrap`): OIDC `ui_locales` (Core §3.1.2.1, in order) → the user's `language` setting (`/user-settings`, the query the preferences page shares) → the tenant default (`branding.metadata.default_locale`) → the browser. The first tag whose language has a catalog wins and is kept whole for dates; `<html lang>` follows it. `ui_locales` is already in `FLOW_PARAMS`, so it survives detours.
- **Backend:** a pushed (PAR) request carries `ui_locales` only server-side. `askForLoginAndResume` (`internal/oauth/handler_authorize.go`) now returns it with `login_required` (`apperror.OAuthError.UILocales`, `ui_locales,omitempty`), and `OAuthAuthorizePage` adds it to the login URL. No table changed. Test: `TestOAuthAuthorizeHandler_RequestURI` "login_required carries the pushed ui_locales with the request_id" / "…omits ui_locales the request did not send".
- **Per-locale branding copy:** `login_page_content[page].title|subtitle` is `{ "en": "…", "fr": "…" }`; resolution is locale → its language → English → catalog default; a plain string is the English copy (`lib/branding/loginPageContent.ts`). The console editor writes this shape (UIX-018).
- **Dates and numbers:** `src/lib/format.ts` (`formatDateTime`, `formatRelative`, `formatNumber` on `Intl`); `AccountDevicesPage`, `AccountSessionsPage`, `ConsentsCard`, `AccountProfilesPage` (birthdate in UTC, so it no longer shows a day early west of Greenwich) and `DeletionScheduledPage` use it. Counts and durations are ICU plurals.
- **Lint:** `eslint-plugin-i18next` 6.1.5 `no-literal-string` on all of `src/pages` and `src/components`, plus sinks for toasts, `setError`, yup messages and object copy over all of `src`.
- **Tests:** `src/i18n/locale.test.tsx` (resolution order; `ui_locales=fr` selects the `fr` test catalog `src/test/fixtures/fr.json`, sets `<html lang="fr">` and falls back to English per key; user preference and tenant default), `src/lib/format.test.ts` (en-US and de-DE), `src/lib/branding/loginPageContent.test.ts`, `src/test/pseudoLocale.test.tsx` (status pages, account shell, splash and error page), and `OAuthAuthorizePage.test.tsx` (PAR `ui_locales` reaches the login URL).
- **Copy that changed on purpose:** "1 second"/"1 character" plurals (were "1 seconds"/"1 characters"); invalid timestamps show "—" instead of "Invalid Date".
- **Left open:** only `en` ships (`fr` is a test fixture); the console has no field for `branding.metadata.default_locale` yet (set through the API); catalogs are bundled, not loaded per locale — fine for one language, revisit when a second ships.
