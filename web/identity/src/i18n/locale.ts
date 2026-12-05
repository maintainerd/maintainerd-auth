/**
 * Which locale the hosted pages render in (UIX-117). The first candidate whose
 * language has a catalog wins, in this order:
 *   1. the relying party's `ui_locales` (OIDC Core §3.1.2.1, space-separated,
 *      most preferred first),
 *   2. the signed-in user's `language` setting,
 *   3. the tenant's default (`branding.metadata.default_locale`),
 *   4. the browser's languages.
 * The winning tag is kept whole (`en-GB`, not `en`) so dates and numbers follow
 * its region while messages fall back to the language's catalog.
 */
export interface LocaleSources {
  uiLocales?: string | null
  userPreference?: string | null
  tenantDefault?: string | null
  browser?: readonly string[]
}

function canonical(tag: string): string | undefined {
  try {
    return Intl.getCanonicalLocales(tag)[0]
  } catch {
    return undefined
  }
}

export function resolveLocale(sources: LocaleSources, supported: readonly string[], fallback: string): string {
  const candidates = [
    ...(sources.uiLocales?.split(/\s+/) ?? []),
    sources.userPreference,
    sources.tenantDefault,
    ...(sources.browser ?? []),
  ]
  for (const raw of candidates) {
    const tag = raw?.trim() ? canonical(raw.trim()) : undefined
    if (tag && supported.includes(new Intl.Locale(tag).language)) return tag
  }
  return fallback
}

/** The `ui_locales` value on a URL query, if any. */
export function uiLocalesFrom(search: string): string | undefined {
  return new URLSearchParams(search).get('ui_locales')?.trim() || undefined
}
