# UIX-018: The console is not i18n-ready: inline English everywhere, three date-formatting paths, messages built by concatenation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Internationalisation · Consistency |
| Severity | Low |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/**`, `lib/{formatDate,datetime}.ts`, `hooks/useToast.ts`, `services/api/client.ts` |
| Standard | ICU MessageFormat; `Intl.DateTimeFormat`/`Intl.NumberFormat`; one translation seam |
| Found | Frontend audit 2026-12-03 |

## Summary
No i18n library or `t()` seam; every label, toast and confirmation is an inline English string. Dates: `date-fns` `format` with fixed patterns in 32 files, `lib/formatDate.ts` in 27, `lib/datetime.ts` in 2, `toLocale*` in 20. Plurals and messages are assembled by concatenation (`services/api/client.ts:256-258` "second${…'s'}", `hooks/useToast.ts`).

## Impact
Translating later means touching every file; dates already render differently across pages (fixed English patterns vs browser locale).

## Recommended fix
1. Add a thin `t()` seam (for example `i18next` or `@lingui` with English only to start) and move strings feature by feature, starting with shared components, errors (UIX-004) and the boot/status pages.
2. One `formatDateTime/formatRelative/formatNumber` in `shared/lib` on `Intl`, locale from the browser (later the tenant); delete the other two paths.
3. ICU plurals for counts and durations.
Coordinate keys and the date helper with identity (UIX-117) so both apps share them.

Preserves: current copy and layouts.

## Acceptance criteria
- [ ] Shared components and error messages read from `t()`.
- [ ] One date/number formatting module; no direct `date-fns` `format` in pages.

## Tests to add
- Formatter tests for two locales and a pseudo-locale smoke test of the shell.

## Related
UIX-117 (identity), UIX-004.

## Fix 2026-12-04
- Not started (i18n seam, one date formatter).

## Fix 2026-12-05
- **One message layer, shared with identity (UIX-117).** `i18next` 27.2.2 + `react-i18next` 18.0.3 + `i18next-icu` 2.7.1 (with its peer `intl-messageformat` 12.2.0). `src/i18n/index.ts` sets it up; `src/i18n/locales/en/<area>.json` is the `en` catalog, one file per area, keys `<area>.<screen or component>.<element>`, type-checked through `src/i18n/i18next.d.ts`, so a missing key fails `tsc`. yup messages use `lazyT`, so they are looked up at validation time. The locale is the browser's; messages fall back to `en`.
- **Extracted:** shared components (`src/components/**`, including the shadcn dialog/sheet/sidebar/splash strings), hooks, services (`unwrap`/`assertSuccess` take a catalog key), `services/api/client.ts` errors, `useToast`, every yup schema in `lib/validations`, the boot and status pages, and every page area: apis, audit-log, authentication, branding, clients, dashboard, event-routes, event-types, events, identity-providers, invitations, log-monitoring, messaging, monitoring, permissions, policies, registration-flows, roles, security, services, setup, tenant-settings, tenants, users, webhooks, workload-identity. English copy and layout are unchanged.
- **Plurals and messages:** `client.ts` "second${…'s'}" and every `n thing(s)` concatenation (role/permission/user/policy/client dialogs, settings pages) are ICU plurals; `useToast` joins message and detail with one `errors.withDetail` message, and field errors with `errors.fieldError`.
- **One formatter:** `src/lib/format.ts` — `formatDateTime(value, preset)`, `formatRelative(value)`, `formatNumber(value, options)` on `Intl`, plus the datetime-local conversions. Deleted `lib/formatDate.ts` and `lib/datetime.ts`; no `date-fns` `format`/`formatDistanceToNow` and no bare `toLocale*` is left in pages or components (`date-fns` stays for date math and the `yyyy-MM-dd` wire format in `FormDateField`).
- **Branding copy is per locale.** The editor saves `login_page_content[page].title` as `{ "en": "…", … }`, keeping other locales, and reads a legacy plain string as English (`lib/branding/loginPageContent.ts`).
- **Lint:** `eslint-plugin-i18next` 6.1.5 `no-literal-string` (jsx-only, visible props) on all of `src/pages` and `src/components`, plus `no-restricted-syntax` sinks for toasts, `setError`, yup messages and `{ title: '…' }` copy, also over hooks and lib (`eslint.config.js`).
- **Bundle:** `i18n-vendor` and `i18n-catalog` are their own chunks; the entry stays under the 500 KB budget (`docs/performance.md`).
- **Tests:** `src/lib/format.test.ts` (en-US and de-DE, presets, relative, numbers, datetime-local), `src/test/pseudoLocale.test.tsx` (sidebar, top bar, 404, status pages, error page and splash in a pseudo-locale have no plain ASCII text), `lib/branding/loginPageContent.test.ts` (per-locale save/read).
- **Copy that changed on purpose:** singular counts now read "1 day", "1 character" (were "1 days"); relative times come from `Intl` ("3 hours ago", was date-fns "about 3 hours ago"); `PP p` gains Intl's comma ("Dec 5, 2026, 3:04 PM"); invalid timestamps show "—" instead of "Invalid Date" or a crash.
- **Left open:** the hosted-page preview defaults in `lib/branding/loginPageContent.ts` (`DEFAULT_LOGIN_PAGE_PREVIEWS`) stay English source text, since they mirror the identity catalog and are saved into tenant data; `src/data/features.json` (feature-search index); the column-visibility menu shows `column.id` (English ids that double as sort keys) — needs a `meta.label` in `DataTableViewOptions`; listing filter options that show raw API enum values; a tenant-level default locale for the console (the browser's is used); a console field for `branding.metadata.default_locale`.
