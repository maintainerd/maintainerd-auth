/**
 * The identity app's one message layer (UIX-117): i18next with ICU
 * MessageFormat, an `en` catalog, and the same key conventions as the console
 * (UIX-018). Keys are `<area>.<screen or component>.<element>`; the areas are
 * the files under `locales/en`. Components call `useTranslation().t`; code
 * outside React (services, yup schemas) imports `i18n` from here.
 */
import i18n, { type ParseKeys } from 'i18next'
import ICU from 'i18next-icu'
import { initReactI18next } from 'react-i18next'
import { en } from './locales/en'
import { resolveLocale, uiLocalesFrom } from './locale'

export const DEFAULT_LOCALE = 'en'

void i18n
  .use(new ICU())
  .use(initReactI18next)
  .init({
    resources: { en: { translation: en } },
    // The tenant and the user's preference are not known yet; useLocaleSync
    // re-resolves once they are.
    lng: resolveLocale(
      { uiLocales: uiLocalesFrom(window.location.search), browser: navigator.languages },
      [DEFAULT_LOCALE],
      DEFAULT_LOCALE,
    ),
    fallbackLng: DEFAULT_LOCALE,
    initAsync: false,
    returnNull: false,
    // React escapes rendered text; escaping here would double-encode.
    interpolation: { escapeValue: false },
  })

/** The languages that have a catalog. */
export function supportedLanguages(): string[] {
  return Object.keys(i18n.store.data)
}

/** A yup message looked up when the field is validated, so it follows the current language. */
export function lazyT(key: ParseKeys, values?: Record<string, unknown>) {
  return () => i18n.t(key, values ?? {})
}

export default i18n
