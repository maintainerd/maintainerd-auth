# UIX-018: The console is not i18n-ready: inline English everywhere, three date-formatting paths, messages built by concatenation

| Field | Value |
|---|---|
| Status | ⬜ Todo |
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
