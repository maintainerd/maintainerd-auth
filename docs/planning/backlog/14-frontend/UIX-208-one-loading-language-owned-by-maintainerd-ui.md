# UIX-208: The two apps load like two products; define one four-tier loading language (boot, route, section, inline) owned by `@maintainerd/ui`

| Field | Value |
|---|---|
| Status | ✅ Done (300 ms minimum splash display left to UIX-110) |
| Type | Design system |
| Severity | Medium |
| Confidence | Confirmed (read in code) |
| Mode | Both |
| Component | `web/console/src/components/layout/AppLoadingScreen.tsx`, `web/identity/src/components/layout/AppLoadingScreen.tsx`, both `components/brand/BrandLockup.tsx`, `maintainerd-ui/src/brand/brand-lockup.tsx`, both `index.html`, both `App.tsx` (root `Suspense`), `console/src/components/layout/PrivateLayout.tsx`, `console/src/components/details/ListSkeleton.tsx`, both `FormSubmitButton.tsx` |
| Standard | WCAG 4.1.3 (status messages), 2.3.3 (`prefers-reduced-motion`); README requirement 2 ("the same loading screens") |
| Found | Frontend audit 2026-12-03 |

## Summary
Owner requirement: "The current loading screens look like different apps." They do:

| | Console | Identity |
|---|---|---|
| Splash background | flat `bg-background` (`AppLoadingScreen.tsx:30`) | auth gradient `.auth-page-background` (`#f7f9fc → #e4ebf6`, `AppLoadingScreen.tsx:37`) |
| Mark | 56px icon, `h-12` image | default 48px, `centered` |
| Lockup component | console `BrandLockup` (default label "Maintainerd-Auth") | identity `BrandLockup` (different props) |
| `role="status"` / `aria-live` | no | yes |
| Before JS | blank white page, then the `#f6f7f9` splash | same |
| Route load inside shell | root `Suspense` only (`App.tsx:92`): full splash or no feedback | root `Suspense` only (`App.tsx:66`) |
| Section loading | `Skeleton` (`bg-accent`) in 68 files | hand-rolled `animate-pulse bg-muted` divs |
| Button busy | "Saveing…" bug, icons spun (UIX-207), `...` | `Loader2`, `…` |

`@maintainerd/ui` has a third `BrandLockup` with a third default tagline ("Opensource Cloud Platform", while the seed says "Open-source Cloud Platform").

## Impact
The first two seconds of every visit look different between the console and the hosted login. A white flash and a jump appear before the splash. Lazy pages give no progress feedback, and section loading is inconsistent.

## Root cause
Each app grew its own loading screen. The library extraction (0.1.0) did not include the loading or bootstrap visuals.

## Recommended fix
Implement `DESIGN-SYSTEM.md` §5 in `@maintainerd/ui`:
1. **Boot.**
   - An inline pre-JS splash in both `index.html`: background set on `<html>`, plus the inlined logo SVG at the exact position the React splash will use.
   - `<AppSplash branding message>` in the library replaces both `AppLoadingScreen`s, uses the one `BrandLockup`, and has `role="status" aria-live="polite"`.
   - It shows only after 150 ms and stays at least 300 ms.
   - The background is `--md-auth-page-bg` in both apps.
2. **Route.** `<RouteProgress />`: a 2px indeterminate `--primary` bar under the top panel. Every layout wraps `<Outlet />` in `<Suspense fallback={<RouteProgress />}>`. The root `Suspense` keeps `AppSplash` for first paint only.
3. **Section.** `Skeleton` (UIX-206 style) plus `TableSkeleton`, `ListSkeleton` (moved from the console), `FormSkeleton` and `DetailHeaderSkeleton`. No spinners in sections.
4. **Inline.** `Button` gains `loading` and `loadingText`: it keeps its width, swaps the leading icon for `Loader2`, sets `aria-busy` and `disabled`. `FormSubmitButton` becomes a thin wrapper or goes away (fixes UIX-207 for good).
5. Copy: "Signing in…", "Saving…". The splash message is the only text that changes between transition screens.
6. Reduced motion: a static dot instead of the spinner, and a static segment instead of the bar.

## Acceptance criteria
- [ ] Console and identity boot screens are pixel-identical apart from the tenant's logo and label and the message line (screenshot diff).
- [ ] No white flash on a hard reload (throttled "Slow 4G" recording).
- [ ] Navigating to a not-yet-loaded console page keeps the shell and shows `RouteProgress`.
- [ ] `grep -rn "animate-pulse\|animate-spin" src/pages` returns 0 in both apps (all loading comes from the library).
- [ ] The splash announces its message to screen readers once.

## Tests to add
- Library: `AppSplash` (role and message, delayed show), `Button loading` (`aria-busy`, disabled, width kept), skeleton patterns render `aria-hidden`.
- Console: `PrivateLayout` renders `RouteProgress` while a lazy child suspends.

## Related
UIX-207, UIX-206, UIX-210; README requirements 2 and 3; DESIGN-SYSTEM.md §5.

## Fix 2026-12-03
The library owns four tiers (new `maintainerd-ui` files `src/components/ui/app-splash.tsx`, `route-progress.tsx`, `skeleton-patterns.tsx`, plus `Button` `loading`/`loadingText`). Both apps carry identical copies, guarded by the drift test.
1. **Boot.** `AppSplash` (`role=status`, `aria-live=polite`, `aria-busy`) shows nothing but the `--md-auth-page-bg` background for 150 ms, then the lockup and one `Loader2` + `message…` line. Both `AppLoadingScreen`s keep their names and branding mapping but render `AppSplash` with their `BrandLockup` (console now 48px like identity). Both `index.html` files paint `#f6f7f9` (until a theme attribute is set) and a centred 48px `/logo.svg` before JS, so there is no white flash.
2. **Route.** The console's `PrivateLayout` wraps `<Outlet />` in `<Suspense fallback={<RouteProgress />}>`: a 2px `--primary` indeterminate bar under the top panel, shown after 150 ms, static under reduced motion. Identity pages each render their own layout, so they have no persistent shell to keep; its root `Suspense` stays.
3. **Section.** `TableSkeleton`, `ListSkeleton` (the console's now re-exports it), `FormSkeleton` and `DetailHeaderSkeleton`, all `aria-hidden`. Identity's hand-rolled pulses (`MfaShell`, `MFAPage`, `RegisterForm`) use `Skeleton`. The section spinners in `LoginForm` (sign-in methods), `OAuthGrantsPage` and `RegisterInviteForm` are skeletons with an `sr-only` status line.
4. **Inline.** `Button loading` keeps the label, hides the leading icon and shows the spinner, and sets `aria-busy` and `disabled`. `loadingText` alone changes the label. `FormSubmitButton` is a thin wrapper. The console's connect/assign/delete dialogs and identity's provider, magic-link and resend buttons use it.

`grep -rn "animate-pulse\|animate-spin" src/pages` returns 0 in both apps. A global `prefers-reduced-motion` rule stops the spinner and pulse.

Tests: library `loading.test.tsx` covers splash role, message and delay; the progress bar delay; skeletons being `aria-hidden`; and `Button loading` (busy, disabled, label kept, `loadingText`). The `FormSubmitButton` tests in both apps pass on the wrapper.

Auth commit `feat(ui): one loading language in both apps (UIX-208)`. Library patch `08-UIX-208`.

Open:
- The 300 ms minimum splash display and button width-locking on press are not implemented. Both depend on the bootstrap restructure (UIX-110) or a ref-merging Button.
- There is no `PrivateLayout` suspend test.
- The new components are not exported from the library's `src/index.ts` (owner's uncommitted file); export lines are listed in UIX-210.
