/**
 * ARC-017 guard: code both apps need lives in the @maintainerd/auth-platform
 * workspace package (web/platform). What is still at the same path under src/
 * in both apps is listed here, and this file is identical in both apps.
 *  - SHIMS only re-export the package, so existing importers keep their path;
 *    they hold no code. Delete one once its importers use the package.
 *  - SHARED files are app-level copies that cannot move (each app's entry, its
 *    catalog typing, and these guards); they must stay byte-identical.
 *  - DIVERGED files may only leave the list (converged, moved or deleted); a
 *    stale entry fails, so a fix also deletes its entry.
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
  "i18n/i18next.d.ts",
  "main.tsx",
  "test/platformDrift.test.ts",
  "test/semanticColors.test.ts",
]

const DIVERGED = [
  "App.tsx",
  "app/boot.test.ts",
  "app/boot.ts",
  "app/routes.tsx",
  "components/ErrorBoundary.tsx",
  "components/auth/AppBootstrap.test.tsx",
  "components/auth/AppBootstrap.tsx",
  "components/auth/RouteGuard.tsx",
  "components/brand/BrandLockup.tsx",
  "components/card/SettingsCard.tsx",
  "components/card/index.ts",
  "components/details/ListingItemCard.test.tsx",
  "components/details/ListingItemCard.tsx",
  "components/details/index.ts",
  "components/form/FormPasswordField.tsx",
  "components/form/fieldStandard.test.tsx",
  "components/form/index.ts",
  "components/icon/MaintainedAuthIcon.tsx",
  "components/inputs/FormEmailField.tsx",
  "components/inputs/FormPasswordFieldWithPolicy.tsx",
  "components/inputs/FormPhoneField.tsx",
  "components/inputs/FormUrlField.tsx",
  "components/inputs/index.ts",
  "components/layout/AppLoadingScreen.tsx",
  "components/layout/LoginLayout.tsx",
  "components/stepup/StepUpDialog.test.tsx",
  "components/stepup/StepUpDialog.tsx",
  "components/stepup/StepUpProvider.tsx",
  "hooks/useAuth.ts",
  "hooks/useStepUp.ts",
  "hooks/useTenant.ts",
  "hooks/useToast.test.ts",
  "hooks/useToast.ts",
  "i18n/index.ts",
  "i18n/locales/en/common.json",
  "i18n/locales/en/components.json",
  "i18n/locales/en/errors.json",
  "i18n/locales/en/index.ts",
  "i18n/locales/en/status.json",
  "i18n/locales/en/validation.json",
  "index.css",
  "lib/branding/authUiTemplates.test.ts",
  "lib/branding/authUiTemplates.ts",
  "lib/branding/loginPageContent.test.ts",
  "lib/branding/loginPageContent.ts",
  "lib/constants/dropdownOptions.ts",
  "lib/constants/index.ts",
  "lib/mfaMethods.ts",
  "lib/queryClient.ts",
  "lib/validations/index.ts",
  "pages/login/LoginPage.tsx",
  "pages/logout/LogoutPage.tsx",
  "pages/no-access/NoAccessPage.tsx",
  "pages/not-found/NotFoundPage.tsx",
  "pages/service-unavailable/ServiceUnavailablePage.tsx",
  "pages/tenant-unavailable/TenantUnavailablePage.tsx",
  "services/api/auth/index.ts",
  "services/api/auth/types.ts",
  "services/api/client.csrf.test.ts",
  "services/api/client.ts",
  "services/api/config.ts",
  "services/api/errors.ts",
  "services/api/mfa/index.ts",
  "services/api/oauth/index.ts",
  "services/api/tenants/index.test.ts",
  "services/api/tenants/index.ts",
  "services/api/tenants/types.ts",
  "services/index.ts",
  "test/a11y.test.tsx",
  "test/pseudoLocale.test.tsx",
  "test/utils.tsx",
  "utils/branding.ts",
  "utils/oauthFlow.test.ts",
  "utils/oauthFlow.ts",
  "utils/postAuthRoute.test.ts",
  "utils/postAuthRoute.ts",
]

// May only go down (ARC-017).
const DIVERGED_MAX = 76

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
  const listed = [...SHIMS, ...SHARED, ...DIVERGED]
  expect(new Set(listed).size).toBe(listed.length)
  expect(samePath.filter((path) => !listed.includes(path)).sort()).toEqual([])
})

it("keeps the shared files identical in both apps", () => {
  expect(SHARED.filter((path) => !samePath.includes(path) || !same(path))).toEqual([])
})

it("drops a diverged entry once it converges or goes away", () => {
  expect(DIVERGED.filter((path) => !samePath.includes(path) || same(path))).toEqual([])
  expect(DIVERGED.length).toBeLessThanOrEqual(DIVERGED_MAX)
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
