import { applyTheme, savedThemeFromMetadata } from "@maintainerd/auth-platform/theme/theme"
import { markThemeReady } from "@maintainerd/auth-platform/lib/splash"
import type { BrandingPublic } from "@/services/api/tenants/types"
import { resolveBrandingLogoUrl } from "@/utils/branding"

const PRODUCT_NAME = "Maintainerd"
const icon = () => document.querySelector<HTMLLinkElement>("link[rel~='icon']")
const ownIcon = icon()?.getAttribute("href") ?? ""

export function clearConsoleTheme() {
  applyTheme(null)
  document.title = PRODUCT_NAME
  icon()?.setAttribute("href", ownIcon)
}

/** Puts what the organization changed over the look of the package (UIX-387), with its name and icon on the tab. */
export function applyConsoleTheme(branding?: BrandingPublic | null) {
  applyTheme(savedThemeFromMetadata(branding?.metadata))
  document.title = branding?.company_name || PRODUCT_NAME
  icon()?.setAttribute("href", resolveBrandingLogoUrl(branding?.favicon_url || branding?.logo_url) ?? ownIcon)
  if (branding) markThemeReady()
}
