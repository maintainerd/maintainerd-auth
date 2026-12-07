/**
 * ARC-017 guard: code both apps need lives in the @maintainerd/auth-platform
 * workspace package (web/platform). What is still at the same path under src/
 * in both apps is listed here, and this file is identical in both apps.
 *  - SHIMS only re-export the package, so existing importers keep their path;
 *    they hold no code. Delete one once its importers use the package.
 *  - SHARED files are app-level copies that cannot move (each app's entry, its
 *    catalog typing, these guards, and glue that imports the app's own hooks
 *    and dialog); they must stay byte-identical.
 *  - DIVERGED files may only leave the list (converged, moved or deleted); a
 *    stale entry fails, so a fix also deletes its entry.
 *  - APP_OWNED files share a path but do a different job in each app, on
 *    purpose; they follow the same stale-entry rule and count toward the cap.
 * A new same-path file goes to the package, never in DIVERGED. No app file
 * may be a copy of a package file.
 */
import { readFileSync, readdirSync } from "node:fs"
import { basename, join, relative, resolve, sep } from "node:path"
import { expect, it } from "vitest"

const SHIMS = [
  "lib/format.ts",
  "lib/webauthn.ts",
  "services/api/_lib/unwrap.ts",
  "services/api/stepUp.ts",
  "services/api/types.ts",
]

const SHARED = [
  "components/stepup/StepUpProvider.tsx",
  "i18n/i18next.d.ts",
  "main.tsx",
  "test/platformDrift.test.ts",
  "test/semanticColors.test.ts",
]

const DIVERGED = [
  "components/ErrorBoundary.tsx",
  "components/auth/AppBootstrap.test.tsx",
  "components/auth/AppBootstrap.tsx",
  "components/auth/RouteGuard.tsx",
  "components/brand/BrandLockup.tsx",
  "components/card/SettingsCard.tsx",
  "components/details/ListingItemCard.test.tsx",
  "components/details/ListingItemCard.tsx",
  "components/form/FormPasswordField.tsx",
  "components/form/fieldStandard.test.tsx",
  "components/icon/MaintainedAuthIcon.tsx",
  "components/inputs/FormEmailField.tsx",
  "components/inputs/FormPasswordFieldWithPolicy.tsx",
  "components/inputs/FormPhoneField.tsx",
  "components/inputs/FormUrlField.tsx",
  "components/layout/AppLoadingScreen.tsx",
  "components/layout/LoginLayout.tsx",
  "components/stepup/StepUpDialog.test.tsx",
  "components/stepup/StepUpDialog.tsx",
  "hooks/useAuth.ts",
  "hooks/useStepUp.ts",
  "hooks/useTenant.ts",
  "hooks/useToast.test.ts",
  "hooks/useToast.ts",
  "lib/branding/authUiTemplates.test.ts",
  "lib/branding/authUiTemplates.ts",
  "pages/no-access/NoAccessPage.tsx",
  "pages/not-found/NotFoundPage.tsx",
  "pages/service-unavailable/ServiceUnavailablePage.tsx",
  "pages/tenant-unavailable/TenantUnavailablePage.tsx",
  "services/api/auth/index.ts",
  "services/api/auth/types.ts",
  "services/api/client.csrf.test.ts",
  "services/api/client.ts",
  "services/api/errors.ts",
  "services/api/mfa/index.ts",
  "services/api/oauth/index.ts",
  "services/api/tenants/index.test.ts",
  "services/api/tenants/index.ts",
  "services/api/tenants/types.ts",
  "utils/branding.ts",
  "utils/oauthFlow.test.ts",
  "utils/oauthFlow.ts",
]

// Same path, different job on purpose (ARC-017): converging these would change
// what users see or merge two unrelated modules. Each group says why.
const APP_OWNED = [
  // Each app's composition root, routes and boot sequence.
  "App.tsx",
  "app/boot.test.ts",
  "app/boot.ts",
  "app/routes.tsx",
  // Each app's own catalog and stylesheet. Copy the package reads has the same
  // key in both (components.api.*, components.webauthn.*, components.mfaMethods.*).
  "i18n/locales/en/common.json",
  "i18n/locales/en/components.json",
  "i18n/locales/en/errors.json",
  "i18n/locales/en/index.ts",
  "i18n/locales/en/status.json",
  "i18n/locales/en/validation.json",
  "index.css",
  // Identity resolves the language from ui_locales and the tenant; the console
  // from the browser.
  "i18n/index.ts",
  // Barrels and constants that list each app's own modules.
  "components/card/index.ts",
  "components/details/index.ts",
  "components/form/index.ts",
  "components/inputs/index.ts",
  "lib/constants/dropdownOptions.ts",
  "lib/constants/index.ts",
  "lib/validations/index.ts",
  "services/index.ts",
  // Different policies on purpose: the console toasts failed queries and retries
  // mutations once; identity's screens render their own errors and never retry
  // a verify, which would burn an attempt.
  "lib/queryClient.ts",
  // Each app's endpoint map: the control plane vs the public plane.
  "services/api/config.ts",
  // Each app's test harness and the pages its a11y and pseudo-locale sweeps render.
  "test/a11y.test.tsx",
  "test/pseudoLocale.test.tsx",
  "test/utils.tsx",
  // Same name, different job: the console's login and logout pages hand off to
  // identity's hosted sign-in; its login-page copy feeds the branding editor's
  // previews, while identity's applies a tenant's overrides to the real pages.
  "pages/login/LoginPage.tsx",
  "pages/logout/LogoutPage.tsx",
  "lib/branding/loginPageContent.test.ts",
  "lib/branding/loginPageContent.ts",
  // Where a signed-in user lands: the console has one dashboard; identity
  // follows the OAuth flow and the account's state.
  "utils/postAuthRoute.test.ts",
  "utils/postAuthRoute.ts",
]

// DIVERGED and APP_OWNED together may only go down (ARC-017).
const DIVERGED_MAX = 74

const here = resolve(process.cwd(), "src")
const other = resolve(process.cwd(), "..", basename(process.cwd()) === "console" ? "identity" : "console", "src")
const platform = resolve(process.cwd(), "..", "platform", "src")

function files(root: string): Set<string> {
  return new Set(readdirSync(root, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(root, join(entry.parentPath, entry.name)).split(sep).join("/")))
}

function same(path: string): boolean {
  return readFileSync(join(here, path)).equals(readFileSync(join(other, path)))
}

const otherFiles = files(other)
const samePath = [...files(here)].filter((path) => otherFiles.has(path))

it("lists every same-path file exactly once", () => {
  const listed = [...SHIMS, ...SHARED, ...DIVERGED, ...APP_OWNED]
  expect(new Set(listed).size).toBe(listed.length)
  expect(samePath.filter((path) => !listed.includes(path)).sort()).toEqual([])
})

it("keeps the shared files identical in both apps", () => {
  expect(SHARED.filter((path) => !samePath.includes(path) || !same(path))).toEqual([])
})

it("drops a diverged entry once it converges or goes away", () => {
  expect([...DIVERGED, ...APP_OWNED].filter((path) => !samePath.includes(path) || same(path))).toEqual([])
  expect(DIVERGED.length + APP_OWNED.length).toBeLessThanOrEqual(DIVERGED_MAX)
})

// Comments, then only `export … from "@maintainerd/auth-platform/…"` lines.
const SHIM = /^(\/\/[^\n]*\n)*(export (type )?(\*|\{[^}]*\}) from ['"]@maintainerd\/auth-platform\/[\w/]+['"]\n)+$/

it("keeps the shims to re-exports of the package", () => {
  expect(SHIMS.filter((path) => !samePath.includes(path) || !SHIM.test(readFileSync(join(here, path), "utf8")))).toEqual([])
})

it("never copies a package file into the app", () => {
  const ours = [...files(here)].map((path) => readFileSync(join(here, path)))
  const copies = [...files(platform)].filter((path) => ours.some((body) => body.equals(readFileSync(join(platform, path)))))
  expect(copies).toEqual([])
})
