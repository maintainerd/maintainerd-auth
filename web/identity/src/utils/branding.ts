import { brandLabel } from '@maintainerd/auth-platform/lib/brandNames'
import type { BrandingPublic } from '@/services/api/tenants/types'
import { API_CONFIG } from '@/services/api/config'
import { applyTheme, themeValues, savedThemeFromMetadata } from '@maintainerd/auth-platform/theme/theme'
import { markThemeReady } from '@maintainerd/auth-platform/lib/splash'

/**
 * Where to load a picture from. An uploaded one is stored as a path on the
 * public API (`/public/branding/images/{uuid}`), so it stays right when the
 * host changes; a link is used as it is.
 */
export function resolveBrandingLogoUrl(url: string | null | undefined): string | null {
  if (!url) return null
  return url.startsWith('/public/branding/') ? `${API_CONFIG.BASE_URL}${url}` : url
}

/** The logo for a dark surface: the one the theme has for it, else the logo itself. */
export function darkSurfaceLogoUrl(branding: BrandingPublic | null | undefined): string | null {
  const own = branding?.metadata?.logo_dark_url
  return resolveBrandingLogoUrl((typeof own === 'string' && own) || branding?.logo_url)
}

/** The parts of the sign-in page that only this app has; index.css reads them. */
const SIGN_IN_VARIABLES: Record<string, string> = {
  'colors.authVisualPanelBackground': '--auth-visual-panel-background',
  'colors.authVisualPanelText': '--auth-visual-panel-foreground',
  'colors.authVisualPanelOverlay': '--auth-visual-panel-overlay',
  'colors.authDecorativeLight': '--auth-decorative-light',
  'colors.authDecorativeDark': '--auth-decorative-dark',
  'colors.authProgressPanelBackground': '--auth-progress-panel-background',
  'colors.authSecurityPanelBackground': '--auth-security-panel-background',
}

const PLAIN_COLOR = /^(#[\da-f]{3,8}|(rgba?|hsla?|oklch|color-mix)\([^;{}<>]+\)|[a-z]+)$/i

/**
 * Puts what the organization changed over the look of the package (UIX-387), with
 * its name and icon on the browser tab. The returned function takes it away.
 */
export function applyBranding(branding?: BrandingPublic | null): () => void {
  const root = document.documentElement
  const icon = document.querySelector<HTMLLinkElement>("link[rel~='icon']")
  const previous = { title: document.title, icon: icon?.getAttribute('href') }
  const theme = savedThemeFromMetadata(branding?.metadata)

  applyTheme(theme)
  const values = themeValues(theme)
  for (const [id, variable] of Object.entries(SIGN_IN_VARIABLES)) {
    if (PLAIN_COLOR.test(values[id])) root.style.setProperty(variable, values[id])
  }

  if (branding) {
    markThemeReady()
    document.title = brandLabel(branding.identity_logo_label || branding.logo_label, branding.company_name)
    const tabIcon = resolveBrandingLogoUrl(branding.favicon_url || branding.logo_url)
    if (tabIcon) icon?.setAttribute('href', tabIcon)
  }

  return () => {
    applyTheme(null)
    Object.values(SIGN_IN_VARIABLES).forEach((variable) => root.style.removeProperty(variable))
    document.title = previous.title
    if (previous.icon) icon?.setAttribute('href', previous.icon)
  }
}

/**
 * The logo of an application: one an operator uploaded here, or an https link
 * (UIX-386). Anything else is never loaded: a client may have written it itself.
 */
export function appLogo(url: string | null | undefined): string | undefined {
  return url && (url.startsWith('/public/branding/') || url.startsWith('https://')) ? resolveBrandingLogoUrl(url) ?? undefined : undefined
}
