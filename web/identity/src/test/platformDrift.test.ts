/**
 * ARC-017 guard: console and identity are two copies of one frontend platform
 * until the shared package lands. Every file at the same path under src/ in
 * both apps is listed here, and this file is identical in both apps.
 *  - SHARED files must stay byte-identical: change both copies together.
 *  - DIVERGED files may only leave the list (converged, renamed or deleted);
 *    a stale entry fails, so a fix also deletes its entry.
 * A new same-path file goes in SHARED as an identical copy, never in DIVERGED.
 * shortcut: copies, not a package, because the Dockerfile builds each app from
 * its own directory; replace with a web/ workspace package when it can change.
 */
import { readFileSync, readdirSync } from "node:fs"
import { basename, join, relative, resolve, sep } from "node:path"
import { expect, it } from "vitest"

const SHARED = [
  "components/form/FormInputField.tsx",
  "components/form/FormSelectField.tsx",
  "components/form/FormSubmitButton.test.tsx",
  "components/form/FormSubmitButton.tsx",
  "components/form/serverErrors.test.ts",
  "components/form/serverErrors.ts",
  "i18n/i18next.d.ts",
  "lib/userAgent.test.ts",
  "lib/userAgent.ts",
  "main.tsx",
  "services/api/_lib/unwrap.ts",
  "services/api/debug.ts",
  "test/axe.ts",
  "test/platformDrift.test.ts",
  "test/pseudo.ts",
  "test/semanticColors.test.ts",
  "test/setup.ts",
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
  "lib/format.test.ts",
  "lib/format.ts",
  "lib/mfaMethods.ts",
  "lib/queryClient.ts",
  "lib/validations/index.ts",
  "lib/webauthn.ts",
  "pages/login/LoginPage.tsx",
  "pages/logout/LogoutPage.tsx",
  "pages/no-access/NoAccessPage.tsx",
  "pages/not-found/NotFoundPage.tsx",
  "pages/service-unavailable/ServiceUnavailablePage.tsx",
  "pages/tenant-unavailable/TenantUnavailablePage.tsx",
  "services/api/_lib/unwrap.test.ts",
  "services/api/auth/index.ts",
  "services/api/auth/types.ts",
  "services/api/client.csrf.test.ts",
  "services/api/client.ts",
  "services/api/config.ts",
  "services/api/errors.ts",
  "services/api/mfa/index.ts",
  "services/api/oauth/index.ts",
  "services/api/stepUp.ts",
  "services/api/tenants/index.test.ts",
  "services/api/tenants/index.ts",
  "services/api/tenants/types.ts",
  "services/api/types.ts",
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
const DIVERGED_MAX = 82

const here = resolve(process.cwd(), "src")
const other = resolve(process.cwd(), "..", basename(process.cwd()) === "console" ? "identity" : "console", "src")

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
  const listed = [...SHARED, ...DIVERGED]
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
