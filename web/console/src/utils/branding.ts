import { API_CONFIG } from '@/services/api/config'

/**
 * Where to load a picture from. An uploaded one is stored as a path on the
 * public API (`/public/branding/images/{uuid}`), so it stays right when the
 * host changes; a link is used as it is.
 */
export function resolveBrandingLogoUrl(url: string | null | undefined): string | null {
  if (!url) return null
  return url.startsWith('/public/branding/') ? `${API_CONFIG.PUBLIC_BASE_URL}${url}` : url
}

/** A picture a theme keeps in its metadata, such as the logo for dark backgrounds. */
export function brandImage(branding: { metadata?: Record<string, unknown> | null } | null | undefined, key: 'logo_dark_url' | 'user_card_image_url'): string {
  const value = branding?.metadata?.[key]
  return typeof value === 'string' ? value : ''
}
