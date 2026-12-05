# UIX-013: Console loading, error and 404 states change layout family: the 404 renders a login card inside the shell, the crash screen is hand-styled, and nine settings pages copy their own skeleton

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Consistency · UX |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/App.tsx`, `components/ErrorBoundary.tsx`, `components/layout/{AppLoadingScreen,LoginLayout,PrivateLayout}.tsx`, `components/details/DetailLayout.tsx`, `pages/{not-found,no-access,service-unavailable}/*`, `pages/security/*/…ViewPage.tsx`, `pages/messaging/*/…DeliveryPage.tsx`, `index.html` |
| Standard | One state vocabulary per product (splash, skeleton, error, empty), rendered inside the current layout |
| Found | Frontend audit 2026-12-03 |

## Summary
The cross-app parts (one splash and loading language, themed toasts, busy buttons, dark mode) are owned by UIX-205, UIX-207, UIX-208 and UIX-209. This ticket is the console's own wiring:
1. **404 inside the shell** renders `NotFoundPage`, which uses `LoginLayout` (`min-h-svh` login card), inside `PrivateLayout`'s content area.
2. **Root error boundary** is a hand-styled `<button>` page outside the layout, so the sidebar and top nav vanish; a failed lazy chunk after a deploy lands there as "Something went wrong".
3. **Suspense** is only at the root (`App.tsx:92`), so a cold route shows the full splash instead of an in-shell skeleton.
4. **Nine settings "view" pages** and two delivery pages each hand-build the same skeleton block.
5. **Detail errors** are all "not found" (UIX-004).
6. The splash shows "Maintainerd" until the tenant loads, then the tenant's brand (brand flip), and has no live region.
7. Status-page icon discs use a raw palette colour for one page (`bg-amber-100 text-amber-600`) and tokens for the others.

## Evidence
- `App.tsx:91-92,102,183`; `pages/not-found/NotFoundPage.tsx:16`; `components/layout/LoginLayout.tsx:36-38`.
- `components/ErrorBoundary.tsx:44-65`.
- `pages/security/{mfa/MfaViewPage.tsx:53,lockout/LockoutViewPage.tsx:37,token/TokenViewPage.tsx:37,threat-detection/ThreatViewPage.tsx:36,registration/RegistrationViewPage.tsx:37,session-management/SessionViewPage.tsx:36,password-policies/PasswordPolicyPage.tsx:74}`, `pages/messaging/{sms/SMSDeliveryPage.tsx:56,email/EmailDeliveryPage.tsx:57}`.
- `components/layout/AppLoadingScreen.tsx:20-49` (no `role="status"`; branding via prop); `components/auth/AppBootstrap.tsx:85`.
- `pages/no-access/NoAccessPage.tsx:28-29`.

## Impact
The owner's complaint ("looks like different apps") is visible inside the console itself on every 404, crash and cold route.

## Recommended fix
1. `ShellErrorState` and `ShellNotFound` rendered **inside** `PrivateLayout` (route `errorElement` and the shell's `*` route); the public `*` keeps the auth-layout page. Same component, two layouts.
2. Error boundary per layout; the fallback uses `Button` and the brand lockup; `ChunkLoadError` → "A new version is available" + reload.
3. `Suspense` inside `PrivateLayout`'s `<main>` with `PageSkeleton`; the root fallback stays the splash only during boot.
4. One `SettingsViewSkeleton` for the nine pages (then move to `@maintainerd/ui` per UIX-208).
5. Splash: neutral mark until the tenant is known (no default brand that flips), `role="status" aria-live="polite"`; it becomes the shared splash of UIX-208.
6. Status-page discs use semantic tokens (UIX-202).

Preserves: the existing `DetailLayout`, `ListSkeleton`, `EmptyState` (already consistent), the branded status pages.

## Acceptance criteria
- [ ] `/clients/does-not-exist-route` inside the app shows a 404 within the shell (sidebar visible).
- [ ] A thrown error in a page keeps the shell and offers retry; a chunk-load failure offers reload.
- [ ] A cold route shows an in-shell skeleton, not the full splash.
- [ ] One settings-view skeleton component; no hand-built copies.

## Tests to add
- `App.routes.test.tsx`: unknown in-shell path renders `ShellNotFound` inside `PrivateLayout`.
- `ErrorBoundary.test.tsx`: chunk-load error renders the reload state.

## Related
UIX-205, UIX-207, UIX-208, UIX-209, UIX-202, UIX-004, UIX-011, UIX-111 (identity).
