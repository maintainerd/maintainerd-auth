# UIX-111: Seven loading styles, five error-page variants, and toasts for in-flow errors

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX / Consistency |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/components/layout/AppLoadingScreen.tsx`, `web/identity/src/pages/*` status pages, `web/identity/src/App.tsx` (`ToastContainer`), `web/identity/src/hooks/useToast.ts`, `web/console/src/components/layout/AppLoadingScreen.tsx`, `maintainerd-ui` |
| Standard | Owner requirement 2 (one consistent app experience); WCAG 2.2.1, 4.1.3 |
| Found | Frontend audit 2026-12-03 |

## Summary
Inventory with file:line is in IDENTITY-AUDIT.md §2. In short:
- **Loading**: branded splash (identity) vs a different splash (console: plain background, 56 px icon, no `role="status"`); three hand-made skeletons; six plain "Loading…" paragraphs; three inline spinner panels; text-only waits; `LoginSuccessPage` with no loading state, so "You're signed in" and the account grid flash before the redirect to the relying party.
- **Error / status pages**: five variants (icon chip `size-14` vs `size-16`; semibold vs bold; Title Case vs sentence case; primary vs outline button; branding passed or not; raw `bg-red-50`/`bg-amber-50` vs tokens). `ErrorBoundary` has no shell. Account-link, erasure and phone pages use a third style inside `LoginLayout`.
- **Toasts**: 5 s, bottom-right, `theme="light"` fixed; ~90 calls, many for errors the user must read to continue (MFA code wrong, consent, device/CIBA, SMS). Some errors appear twice (inline + toast).
- 52 raw palette classes for status colours.

## Impact
The two apps (and screens inside this one) look like different products; screen-reader and keyboard users miss time-limited toasts; dark mode and tenant theming break on raw colours.

## Recommended fix
1. In `@maintainerd/ui` (coordinate with UIX-208, UIX-209, UIX-210): `SplashScreen` (one design for both apps, `role="status"`), `Skeleton` (exists), `InlineSpinner`, `StatusPage` (icon, title, body, actions, `tone` via status tokens), `InlineAlert`, `EmptyState`.
2. Replace L1-L8 and every status page with them; `LoginSuccessPage` shows the splash ("Returning to {App}…") while a continuation is pending.
3. Rule: in-flow errors are `InlineAlert`s next to the action; toasts only for background confirmations; toasts follow the theme; no error appears twice.
4. Status colours only through tokens (`--success`, `--warning`, `--danger`, `--info`).

## Acceptance criteria
- [ ] Identity and console bootstrap splash are the same component.
- [ ] Every status page uses `StatusPage`; every list loading state uses `Skeleton`.
- [ ] No `showError` on an auth-flow screen.
- [ ] `grep -rnE "(text|bg)-(red|amber|emerald|green)-[0-9]" web/identity/src` finds nothing.

## Tests to add
- Visual/snapshot tests for `StatusPage` tones in light and dark; one test per flow that errors render inline with `role="alert"`.

## Related
UIX-104, UIX-107, UIX-110, UIX-112, UIX-116, UIX-208 (one loading language), UIX-209 (themed toasts), UIX-210 (both apps consume maintainerd-ui).

## Fix 2026-12-04
- One list loading state: `ListSkeleton` replaces eleven "Loading …" paragraphs (console: role/permission/policy/user/client/provider pickers, branding clients, checkbox options; identity: sessions, devices, consents, profiles). `components/details/ListSkeleton.tsx` (both apps) wraps the vendored skeleton rows in a `role="status"` with an sr-only label, so the wait is announced; the vendored `components/ui/skeleton-patterns.tsx` stays a byte copy of @maintainerd/ui (drift guard).
- One not-found card: the fourteen console forms that hand-copied the not-found card now render the shared `StatusMessage variant="shell"`.
- Already on main (`3d33152e`): identity status pages and error boundary on `StatusMessage`, one splash per app (`AppSplash`), login-success splash, in-flow errors inline; `grep -rnE "(text|bg)-(red|amber|emerald|green)-[0-9]" web/identity/src` finds nothing.
- Left: a component shared by both apps (needs `@maintainerd/ui`), themed toasts (UIX-209), and text-only waits inside select placeholders and the policy version viewer (not lists).

**Tests:** `components/details/ListSkeleton.test.tsx` in both apps (status with its label); existing dialog/form/account tests green (single fork); lint clean.

**DB:** none

## Fix 2026-12-06
- **Themed toasts, shared:** both apps now take the toast styles from the package (`styles/toast.css`, via `styles.css` in the console and the toast layer in identity). The app copies of `toast.css` are deleted. `ReactToastify.css` loads before `index.css` so the package's rules win, as before. The container props (`toasterProps`, `useColorMode`) stay in `lib/toaster.ts` because 0.1.0 does not export them (`shortcut:` comment).
- **Splash and status:** both apps render the same `AppSplash`, `RouteProgress`, skeleton patterns and `StatusMessage`, but from app copies. 0.1.0 ships `app-splash`, `route-progress` and `skeleton-patterns` without exporting them, with hard-coded English labels, and has no `StatusMessage`. The copies carry `shortcut:` comments pointing at the release that should export them.
- Left: a package release that exports the splash, route progress, skeleton patterns, toaster helpers and a status message with translatable labels; then both apps import them and delete the copies. Text-only waits are unchanged.

## Fix 2026-12-06
- **One shared component for both apps:** the splash (`AppSplash`), route bar (`RouteProgress`), skeleton patterns and `StatusMessage` now come from `@maintainerd/maintainerd-ui` 0.2.0, with every label passed through the app's `t()`. The app copies are deleted (see the second UIX-210 Fix 2026-12-06). Toast props (`toasterProps`, `useColorMode`) come from the package too.
- **Text-only waits replaced with the shared loading tier (console):**
  - `FormSearchableSelectField`: while `loading` and nothing is listed, a `ListSkeleton` with a `role="status"` label replaces the "Loading…" empty line. It sits after the `CommandList`, because a listbox may only hold options. A new `loadingText` prop carries the specific label; `PermissionCreateDialog` ("Loading APIs…") and `ApiAddOrUpdateForm` ("Loading services…") pass theirs instead of swapping the trigger placeholder.
  - `AddRolePermissionsDialog` and `AddClientApiDialog` API pickers: the same `ListSkeleton` replaces the "Loading APIs…" `CommandEmpty`.
  - Policy version viewer (`PolicyHistoryTab`): a labelled `FormSkeleton` replaces the "Loading version…" paragraph.
  - Tenant settings panels (rate limit, audit, maintenance): a labelled `FormSkeleton` replaces the centred "Loading … configuration…" text (same class of wait, found while sweeping).
- Every wait keeps announcing its text: the skeleton rows are `aria-hidden` and the label is an sr-only line in a `role="status"` region.

**Tests:** `components/inputs/FormSearchableSelectField.test.tsx` (new: filtering, empty, labelled skeleton, fallback label, options kept while refetching, error wiring); `PolicyHistoryTab.test.tsx` (version skeleton); `AddRolePermissionsDialog.test.tsx` (API list skeleton, no empty text while loading); `SettingsPanels.test.tsx` (settings skeletons).
