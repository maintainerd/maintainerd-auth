# UIX-210: Neither auth app uses `@maintainerd/ui`; the console carries 24 primitive copies and the brand CSS, identity a forked 520-line brand layer, and five repos copy the token block

| Field | Value |
|---|---|
| Status | ✅ Done (both apps on `@maintainerd/maintainerd-ui` 0.3.0 under the one `data-md-theme` scope; identity's `data-identity-theme` fork is gone — see the third Fix 2026-12-06) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (diffed) |
| Mode | Both |
| Component | `web/console/src/components/ui/*` (24 primitives + 1 test), `web/console/src/styles/console-theme.css` (734 lines), `web/console/src/index.css:1-177`; `web/identity/src/components/ui/*` (9 files), `web/identity/src/index.css:1-124,453-976`; both `package.json`; `maintainerd-ui` |
| Standard | Single source of truth for design tokens and primitives (W3C Design Tokens CG practice) |
| Found | Frontend audit 2026-12-03 |

## Summary
`@maintainerd/ui` 0.1.0 was extracted from the console but is consumed by nothing. `grep "@maintainerd/ui" web/*/package.json` returns no hits.

- **Console.** 24 primitives, 20 of which differ from the library only by import path (`@/lib/utils` vs `../../lib/utils`). The exceptions:
  - `sidebar.tsx` (16 lines);
  - `field.tsx` (6), `calendar.tsx` (4) and `command.tsx` (4).
  
  `console-theme.css` equals the library's `brand/*.css` apart from comments.
- **Identity.** 9 primitives: 8 the same as the console, and `dialog.tsx` carries a real fix the library lacks. A forked brand layer under `html[data-identity-theme="active"]` with its own fallbacks.
- **Tokens.** The token block is copied five times: the library, the console, identity, `maintainerd/web/console` and `maintainerd-secret/web/console`.

Every fix in UIX-201…209 would otherwise be made three to five times and drift again.

## Evidence
- Per-file diff counts (console vs library): 20 primitives differ by exactly the import line (and `checkbox.test.tsx` is identical); calendar 4, command 4, field 6, sidebar 16 changed lines.
- `diff` of `console-theme.css` against the concatenated `brand/*.css` with comments stripped: only comment lines differ.
- `identity/src/components/ui/dialog.tsx:61` adds `max-h-[calc(100dvh-2rem)] overflow-y-auto`.
- Theme scope: `maintainerd-ui/src/styles/brand/index.css:5` (`data-console-theme`) vs `identity/src/index.css:456` (`data-identity-theme`).
- `BrandLockup` exists three times with three APIs and three default labels (console "Maintainerd-Auth", library "Maintainerd" / "Opensource Cloud Platform", seed "Open-source Cloud Platform").

## Impact
The design system cannot change in one place. The two auth apps already disagree on `--input`, `--primary-foreground` (UIX-204), the theme attribute and the loading screens.

## Root cause
The extraction stopped before the migration step.

## Recommended fix
Follow `DESIGN-SYSTEM.md` §6:
1. Land the token and state fixes in the library (UIX-201, 203, 206) plus identity's dialog fix. Release `0.2.0`.
2. Depend on it from both apps: a workspace or `file:` link now, the registry version once published. Each `index.css` becomes `@import "tailwindcss"; @import "@maintainerd/ui/styles.css";` plus app-only rules (identity's `.auth-split-*` art, `auth-account-*`).
3. Console: codemod `@/components/ui/<x>` → `@maintainerd/ui`; delete `src/components/ui/*` (keep `sidebar.tsx` until its drift is upstreamed) and `console-theme.css`. Expect no visual change.
4. Identity: move to the library's scope attribute. In the library, rename to a neutral `data-md-theme` and accept `data-console-theme` for one minor version. Delete `index.css:453-976` apart from identity-only rules.
5. Move `BrandLockup`, the loading tiers (UIX-208), `Toaster` (UIX-209) and a shared `readableOn()` (UIX-204) into the library.
6. Guardrails: ESLint `no-restricted-imports` for `@/components/ui/*`; the raw-hue grep from UIX-202; the library's contrast test from UIX-201.
7. Afterwards: `maintainerd/web/console` and `maintainerd-secret/web/console` follow the same steps (separate tickets in those repos).

Preserves: runtime branding (`consoleTheme.ts`, `identity/utils/branding.ts` keep mapping tenant JSON to `--md-*`), the `--md-*` contract names, and identity's decorative auth art.

## Acceptance criteria
- [ ] Both apps list `@maintainerd/ui` as a dependency, and `src/components/ui/` holds at most the documented exceptions.
- [ ] Neither app declares `:root`/`.dark` palette tokens or brand `[data-slot]` rules of its own.
- [ ] One theme-scope attribute is used by both apps.
- [ ] Console and identity visual regression screenshots are unchanged by step 3 (pure refactor).
- [ ] The ESLint rule fails a new `@/components/ui/button` import.

## Tests to add
- Move `checkbox.test.tsx` (identical in both) and the other primitive tests to the library only.
- One smoke test per app: the app's `index.css` resolves `--primary` from the library.

## Related
UIX-201…209, UIX-211; README requirement 2 ("one consistent app experience").

## Fix 2026-12-03
Owner decision: publish `@maintainerd/ui` publicly to npm under the `@maintainerd` scope.

**Done now**
- Every token, colour and component change from UIX-201…209 is made identically in `maintainerd-ui/src` and in the app copies. The library changes ship as ten ordered patches (`.uix-ui-patches/01-UIX-203.patch` … `10-UIX-210-npm-release.patch`, in the auth worktree root) because this agent cannot run git in the maintainerd-ui checkout. They apply cleanly in order with `patch -p1` on the current maintainerd-ui working tree and never touch `README.md`, `src/index.ts` or `src/brand/`.
- **Drift guard:** `web/console/src/test/designSystemSync.test.ts` and `web/identity/src/test/designSystemSync.test.ts` compare each copy with the library source and fail on drift. Import lines are ignored. They cover the primitives in `components/ui`, `fieldControl.ts`/`FieldShell.tsx`, the palette, Tailwind bridge and base CSS (console byte-for-byte; identity by token declarations), the console's `console-theme.css` against `brand/*.css`, `toast.css`, `lib/contrast.ts` and `lib/toaster.ts`. The library is found through `MAINTAINERD_UI_DIR` or as a `maintainerd-ui` sibling of any ancestor directory. The suite skips when it is absent (auth CI, Docker build).
- **Release workflow (library patch 10):** `.github/workflows/release.yml` publishes on a `v*` tag. It checks that the tag equals `v` + `package.json` version, then runs `npm ci`, typecheck, test and build, and `npm publish --provenance --access public` with the `NPM_TOKEN` secret. Permissions are `contents: read` and `id-token: write`, and the action SHAs are pinned like the auth repo's (`actions/checkout@3d3c42e…` v7.0.1, `actions/setup-node@8207627…` v7.0.0). `package.json` gains `publishConfig: { "access": "public", "provenance": true }`; `repository` was already set and the version stays `0.1.0`. `RELEASING.md` covers tag → publish, the semver policy and how consumers upgrade.

**Owner actions (in this order)**
1. Create or claim the `@maintainerd` organisation on npmjs.com.
2. Create an npm automation token with publish rights and add it as the `NPM_TOKEN` secret of the `maintainerd-ui` GitHub repository.
3. Commit the owner's pending `src/index.ts`/`src/brand/` work, then add these exports to `src/index.ts`, which the patches deliberately do not touch:
   ```ts
   export { readableOn, contrastRatio, relativeLuminance } from "./lib/contrast"
   export { toasterProps, useColorMode } from "./lib/toaster"
   export { AppSplash } from "./components/ui/app-splash"
   export { RouteProgress } from "./components/ui/route-progress"
   export { TableSkeleton, ListSkeleton, FormSkeleton, DetailHeaderSkeleton } from "./components/ui/skeleton-patterns"
   ```
4. Push the tag: `git tag v0.1.0 && git push origin v0.1.0`. The workflow publishes; nobody runs `npm publish` by hand.

**Switch-over, once `@maintainerd/ui@0.1.0` is on npm** (one PR per app; console first)
1. `cd web/console && npm install @maintainerd/ui@^0.1.0`. This adds `"@maintainerd/ui": "^0.1.0"` to `dependencies` and updates `package-lock.json`. Do the same in `web/identity`.
2. Palette and brand CSS:
   - **Console `src/index.css`:** replace everything from `@custom-variant` to the end (the `@theme`, `:root`, `.dark`, base layer, autofill and colour-input blocks) with `@import "@maintainerd/ui/styles.css";`, keeping `@import "tailwindcss";` first. Delete `src/styles/console-theme.css` and `src/styles/toast.css` and their imports in `main.tsx`/`App.tsx`.
   - **Identity `src/index.css`:** replace lines 1–~150 (the `@theme`/`:root`/`.dark`/base blocks) the same way. Keep its `.auth-*` decorative rules and, until the identity brand fork moves to the library scope attribute (§6 step 4), the `data-identity-theme` block. Delete `src/styles/toast.css`.
3. Components: codemod `@/components/ui/<x>` → `@maintainerd/ui`, and `@/lib/contrast` / `@/lib/toaster` → `@maintainerd/ui`. For example: `grep -rl "@/components/ui/" src | xargs sed -i -E 's#from "@/components/ui/[a-z-]+"#from "@maintainerd/ui"#'`. Then merge duplicate import lines (`npx eslint --fix`). The console keeps `src/components/ui/sidebar.tsx` until its 16-line drift is upstreamed.
4. Delete the copies: `src/components/ui/*` (except the console's `sidebar.tsx`), `src/lib/contrast.ts`, `src/lib/toaster.ts`, `src/components/form/fieldControl.ts` and `FieldShell.tsx` (import `FieldShell` and `fieldControlProps` from `@maintainerd/ui`), and `src/test/designSystemSync.test.ts`. The dependency now guarantees sameness.
5. Verify: `npx tsc --noEmit -p tsconfig.app.json`, `npx vitest run`, `npm run build`, then confirm the Docker build installs the package. `docker build` of the auth image must run `npm ci` in `web/console` and `web/identity` with network access to registry.npmjs.org (the package is public, so no `.npmrc` token is needed). Check that the `npm ci` log lists `@maintainerd/ui` and that the console and hosted login render unchanged.
6. Add the guardrail: ESLint `no-restricted-imports` for `@/components/ui/*`.

**Not done:** identity's forked brand layer and the console's `sidebar.tsx` drift stay as they are (step 4 of DESIGN-SYSTEM §6, after publish).

## Fix 2026-12-06
Both apps now depend on `@maintainerd/maintainerd-ui` at exactly `0.1.0` (published 2026-12-05; renamed from `@maintainerd/ui`). The published tarball builds byte-identical from `maintainerd-ui` `main` (`7d6d450`).

**Switched**
- Primitives, `cn`, `FieldShell` and `fieldControlProps` are imported from the package. `@/components/ui/<x>`, `@/lib/utils` and the field scaffold imports were rewritten in 330 files.
- Console `src/index.css` is now `@import "tailwindcss"; @import "@maintainerd/maintainerd-ui/styles.css";` plus `@source "../node_modules/@maintainerd/maintainerd-ui/dist"`.
- Identity `src/index.css` imports the package's `tokens/`, `base/` and `toast.css` layers and the same `@source`, then keeps its own rules: the tenant typeface on `body`, the `.auth-*` art and the `data-identity-theme` fork. It skips `brand/`, which only styles `data-console-theme` (never set in identity) and would add ~40 KB of dead CSS (`shortcut:` comment in the file).
- `react-toastify/dist/ReactToastify.css` moved from `App.tsx` to `main.tsx`, before `index.css`, so the package's toast styles still override it.
- Guardrail: ESLint `no-restricted-imports` in both apps fails any `@/components/ui/*` import except the three kept files.
- Dependencies that only the primitives used (Radix, cva, clsx, cmdk, react-day-picker, tailwind-merge; tw-animate-css in the console) left the apps' `package.json` and come through the package. knip is clean. In identity the transitive Radix avatar/checkbox/popover/switch/tabs/tooltip are locked to the console's versions, not the 2-day-old releases npm resolved first.

**Deleted:** console `components/ui/*` (24 primitives and `checkbox.test.tsx`), `hooks/useMobile.ts`, `styles/console-theme.css`, `styles/toast.css`; identity `components/ui/*` (10 primitives), `styles/toast.css`; in both, `components/form/FieldShell.tsx`, `components/form/fieldControl.ts`, `lib/utils.ts`, `components.json` and `test/designSystemSync.test.ts`. The unused `common.actions.close` and `components.sidebarPrimitive.title/description` catalog keys went with their callers.

**Kept, with `shortcut:` comments (0.1.0 does not export them):** `components/ui/app-splash.tsx`, `route-progress.tsx`, `skeleton-patterns.tsx`, `lib/contrast.ts`, `lib/toaster.ts` in both apps; `components/feedback/StatusMessage.tsx` (both apps) and console `details/SettingsViewSkeleton.tsx` (not in the package); a translated `SidebarTrigger` in console `navigation/AppTopNav.tsx`, because the package hard-codes "Toggle Sidebar" and the pseudo-locale test failed on it.

**Visible differences (package preferred):** the dialog and sheet close button's screen-reader label is the package's English "Close" and the mobile sidebar sheet's screen-reader title is "Sidebar"/"Displays the mobile sidebar." — both were catalog strings with the same English text, and `en` is the only shipped locale; the console calendar's month dropdown uses the browser's locale (`toLocaleString("default")`) instead of the app's date formatter; identity picks up the package's native colour-swatch reset (identity has no colour input). Playwright before/after screenshots of 27 console and identity screens (desktop and mobile) differ only in relative timestamps of seeded rows.

**`/form`:** nothing in either app binds a controller to `FieldShell` (pages use RHF `Controller` with the app's own field components), so no import of `@maintainerd/maintainerd-ui/form` was added.

**Bundle (JS + CSS, raw / gzip):** console 2,484,149 → 2,471,969 B (−0.49%) / 648,230 → 645,445 B (−0.43%); identity 1,265,080 → 1,293,248 B (+2.23%) / 373,052 → 374,763 B (+0.46%). Identity's CSS grows 121,814 → 150,889 B: the utilities of primitives in the package's single `dist/index.js` that identity does not use.

**Checks:** both apps `npx tsc -b --noEmit`, `npm run lint` (with knip), `npx vitest run` (console 1432, identity 448), `npm run test:cov`, `npm audit --omit=dev --audit-level=high`, `npm run build`; `web/e2e` Playwright 16/16 locally against Postgres 16 and Redis 7.

## Fix 2026-12-06
Both apps are on `@maintainerd/maintainerd-ui` **0.2.0** (exact, like 0.1.0; both lockfiles updated). 0.2.0 exports the loading tiers, the status message and the contrast/toaster helpers with every string as a prop, so the copies that 0.1.0 forced are gone.

**Deleted (both apps):** `components/ui/app-splash.tsx`, `components/ui/route-progress.tsx`, `components/ui/skeleton-patterns.tsx` (so `components/ui/` no longer exists), `components/feedback/StatusMessage.tsx`, `lib/contrast.ts`, `lib/toaster.ts`, and the `components/details/ListSkeleton.tsx` wrapper with its test. Every caller imports `AppSplash`, `RouteProgress`, `TableSkeleton`/`ListSkeleton`/`FormSkeleton`, `StatusMessage`, `readableOn`/`relativeLuminance`, `toasterProps`/`useColorMode` from the package root.

**Labels stay translated:**
- `AppLoadingScreen` passes `t("common.status.splash", { message })`, the string the copy built; the package renders `message` verbatim.
- The console's `PrivateLayout` passes `label={t("common.status.loadingPage")}` to `RouteProgress`.
- `ListSkeleton` call sites that used the wrapper's default now pass `label={t("components.loadingScreen.loading")}` (console, 27 sites) or `t("components.listSkeleton.loading")` (identity, `LinkedIdentitiesPage`). The package's `label` renders the same `role="status"` + sr-only span around the `aria-hidden` rows that the wrapper rendered.
- Unused catalog keys removed: `common.status.loadingDefault` (both), `common.status.loadingPage` (identity, which never mounted `RouteProgress`).

**Guardrails:** the ESLint `no-restricted-imports` rule now rejects every `@/components/ui/*` import (no exceptions left); `src/components/ui` is no longer in ESLint's global ignores, knip's `ignore` or the coverage `exclude`. `semanticColors.test.ts` no longer exempts `components/ui/`. Console `SettingsViewSkeleton` stays app-only (not in the package).

**Left: identity's `data-identity-theme` fork.** 0.2.0 cannot absorb it: every one of its 170 brand selectors is `html[data-console-theme="active"]`, there is no neutral scope attribute, and it has no rules for identity's own surfaces. Identity's fork (`web/identity/src/index.css`, 99 `data-identity-theme` rules) restyles the same `data-slot`/`data-variant`/`data-md-*` surfaces with identity fallbacks, plus `[data-auth-identity-shell]`, `[data-auth-identity-account-shell]`, `[data-auth-identity-card]` and `--md-side-panel-section-text`. To fold it in, the package needs:
1. a neutral scope attribute (`data-md-theme="active"`, as §6 step 4 proposes), accepting `data-console-theme` for one minor version;
2. the auth-shell surfaces (`data-auth-identity-*` or neutral `data-md-auth-*` names) and `--md-side-panel-section-text` in `brand/`, with their names in the variable contract;
3. the fallbacks identity uses where they differ from the console's, or a documented decision that the console's win.
Then `identity/utils/branding.ts` sets the neutral attribute and `index.css` drops the fork. The acceptance row "one theme-scope attribute is used by both apps" stays open until then.

**Checks (both apps):** `npm ci`, `npx tsc -b --noEmit`, `npm run lint` (eslint + knip, no unused files), `npm run test:cov` (console 1469 tests, identity 483; thresholds unchanged and met), `npm run test:a11y`, `npm run build`; `web/e2e` Playwright 20/20 against local Postgres 16 and Redis 7.

## Fix 2026-12-06
Both apps, and the shared `web/platform` package (dev and peer dependency), are on `@maintainerd/maintainerd-ui` **0.3.0**, pinned exactly; `web/package-lock.json` (the single workspace lockfile since ARC-017) is updated. 0.3.0 adds the neutral scope `data-md-theme="active"`, the opt-in `data-md-theme-variant="derived"`, and brand rules for identity's shell and card surfaces. `data-console-theme` is deprecated and goes in 0.4.0.

**Console**
- `lib/branding/consoleTheme.ts`: `THEME_ATTRIBUTE = "data-md-theme"`. The console does not set the variant.
- `consoleTheme.test.ts` asserts `data-md-theme`; `styles/README.md` names the new scope and the deprecation.

**Identity**
- `src/index.css` imports `@maintainerd/maintainerd-ui/styles.css` in place of the six separate layers (`tw-animate-css`, `tokens/*` ×3, `base/*` ×2, `toast.css`), so the `brand/` layer now ships to identity. The `@source` lines, the tenant typeface rule, the `.auth-*` art and the unscoped autofill rule stay.
- The `html[data-identity-theme="active"]` fork (99 rules, ~500 lines) is deleted except the five panel rules that read identity's own `--auth-*` variables: `.auth-page-background`, `.auth-form-panel`/`.auth-full-page-panel`, `.auth-split-brand-panel`, `.auth-progress-panel`, `.auth-security-panel`. Those are re-scoped to `html[data-md-theme="active"]` with the same specificity.
- `src/utils/branding.ts` sets `data-md-theme="active"` and `data-md-theme-variant="derived"` where it set `data-identity-theme`. It removes both in the no-metadata branch, and both restore closures put back each attribute's previous value. `data-identity-theme` is no longer set anywhere.
- `branding.test.ts`: the mapping test asserts both attributes on apply and their absence after cleanup. New: `restores the previous theme scope attributes during cleanup (UIX-210)` and `drops the theme scope without metadata and restores it on cleanup (UIX-210)`.
- The direct `tw-animate-css` devDependency is removed. Identity no longer imports it; `styles.css` does, and the package depends on it (as in the console since 0.1.0).

**Rendering parity.** A throwaway Playwright check, not committed, ran against the real stack (`web/e2e` setup, Postgres 16, Redis 7). It loaded each page once with this branch's build and once with `main`'s build of the same app; `main`'s `index.html` and `/assets/*` were served through `page.route`. For each page it compared full-page screenshots pixel by pixel and the computed style of every element under `body` (28 properties), in light and in dark (`.dark` on `<html>`).
- Identity, seeded tenant branding: `/login`, `/register`, `/forgot-password` and `/account/{profile,security,mfa,sessions,devices,identities,settings,data,delete}`. 0 style differences and 0 differing pixels.
- Identity, with the bootstrap's `branding.metadata` replaced by `{}` (every fallback) and by a partial set (three colours, a listing item and a primary-button radius), on the three unauthenticated pages and seven account pages: 0 style differences. The only differing pixels were 12 in one dark sessions view, which had no style difference (a relative timestamp).
- Console: `/`, `/dashboard`, `/users`, `/roles`, `/clients` and `/roles/create`. 0 style differences except the widths of five dashboard activity-list spans, and differing pixels on `/dashboard` and `/users`. Cropped screenshots show these are relative timestamps ("2 seconds ago" vs "1 second ago").

**Bundle (CSS, raw / gzip).** Identity 150,889 → 184,048 B / 21,935 → 24,599 B: the `brand/` layer ships now, replacing the deleted fork. Console 154,817 → 172,905 B / 23,546 → 24,522 B: the 0.3.0 brand layer's `:is()` scope, identity selectors and derived rules.

**Acceptance criteria:** all five are met. One theme-scope attribute (`data-md-theme`) is now used by both apps. Neither app declares palette tokens or brand `[data-slot]` rules of its own. The parity check above covers the no-visual-change row. The other two rows were met by the earlier passes.

**Not in this ticket:** `BrandLockup` is still app-local in both apps, with different props. The `maintainerd/web/console` and `maintainerd-secret/web/console` follow-ups (step 7) belong to those repos. Before 0.4.0 removes `data-console-theme`, nothing here has to change.

**Checks (console, identity, platform):** `npm ci`, `npx tsc -b --noEmit`, `npm run lint` (eslint + knip), `npm run test:cov` (console 1446 tests, identity 592, platform 66; thresholds unchanged and met), `npm run test:a11y`, `npm run build`; `web/e2e` Playwright 20/20 against local Postgres 16 and Redis 7.
