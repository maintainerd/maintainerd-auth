/**
 * Branded auth-page copy.
 *
 * The console's branding editor lets a tenant rewrite the title and subtitle of
 * every hosted auth page and previews the result. This module is the identity
 * app's side of that contract: it reads `metadata.login_page_content` and falls
 * back to the catalog defaults (`loginPages.*`), which mirror the console's
 * DEFAULT_LOGIN_PAGE_PREVIEWS — keep the two in step when adding a page.
 *
 * Overrides are per locale (UIX-117): `login_page_content[page].title` is
 * `{ "en": "…", "fr": "…" }`. English is the fallback for a locale the tenant
 * has not written, and a plain string (written before overrides had locales)
 * is the English copy.
 */
import type { TFunction } from 'i18next'
import type { en } from '@/i18n/locales/en'

export type LoginPageId = keyof typeof en.loginPages

export interface LoginPageCopy {
  title: string
  subtitle: string
}

/**
 * Resolve a page's copy in `locale`: the tenant's override for that locale,
 * its language, or English, else the catalog default. A blank override is
 * "not set", so clearing a field in the console restores the default rather
 * than rendering an empty heading.
 */
export function loginPageCopy(
  metadata: Record<string, unknown> | null | undefined,
  id: LoginPageId,
  t: TFunction,
  locale: string,
): LoginPageCopy {
  const fallback = { title: t(`loginPages.${id}.title`), subtitle: t(`loginPages.${id}.subtitle`) }
  const configured = metadata?.login_page_content
  if (!configured || typeof configured !== 'object') return fallback

  const page = (configured as Record<string, unknown>)[id]
  if (!page || typeof page !== 'object') return fallback

  const record = page as Record<string, unknown>
  return {
    title: readCopy(record.title, locale) ?? fallback.title,
    subtitle: readCopy(record.subtitle, locale) ?? fallback.subtitle,
  }
}

function readCopy(value: unknown, locale: string): string | undefined {
  if (typeof value === 'string') return nonBlank(value)
  if (!value || typeof value !== 'object') return undefined
  const byLocale = value as Record<string, unknown>
  const language = new Intl.Locale(locale).language
  for (const key of [locale, language, 'en']) {
    const copy = typeof byLocale[key] === 'string' ? nonBlank(byLocale[key] as string) : undefined
    if (copy) return copy
  }
  return undefined
}

function nonBlank(value: string): string | undefined {
  const trimmed = value.trim()
  return trimmed === '' ? undefined : trimmed
}
