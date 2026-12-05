import { useLayoutEffect } from 'react'
import { useLocation } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { useAppSelector } from '@/store/hooks'
import { fetchUserSettings } from '@/services/api/account'
import i18n, { DEFAULT_LOCALE, supportedLanguages } from '@/i18n'
import { resolveLocale, uiLocalesFrom } from './locale'

/**
 * Keeps the active language on the resolution order of i18n/locale.ts as its
 * inputs arrive: the URL's ui_locales (kept through the flow by FLOW_PARAMS),
 * the signed-in user's setting (the query the preferences page shares, so a
 * saved change applies at once), the tenant's default, then the browser. Also
 * sets <html lang> for screen readers and hyphenation.
 */
export function useLocaleSync(): void {
  const { search } = useLocation()
  const signedIn = useAppSelector((state) => state.auth.status === 'authenticated')
  const tenantDefault = useAppSelector((state) => state.tenant.currentTenant?.branding?.metadata?.default_locale)
  const { data: settings } = useQuery({
    queryKey: ['account', 'settings'],
    queryFn: fetchUserSettings,
    enabled: signedIn,
    staleTime: Infinity,
  })

  const locale = resolveLocale(
    {
      uiLocales: uiLocalesFrom(search),
      userPreference: signedIn ? settings?.language : undefined,
      tenantDefault: typeof tenantDefault === 'string' ? tenantDefault : undefined,
      browser: navigator.languages,
    },
    supportedLanguages(),
    DEFAULT_LOCALE,
  )

  useLayoutEffect(() => {
    if (i18n.language !== locale) void i18n.changeLanguage(locale)
    document.documentElement.lang = locale
  }, [locale])
}
