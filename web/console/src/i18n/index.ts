/**
 * The console's one message layer (UIX-018): i18next with ICU MessageFormat,
 * an `en` catalog, and the same key conventions as the identity app (UIX-117).
 * Keys are `<area>.<screen or component>.<element>`; the areas are the files
 * under `locales/en`. Components call `useTranslation().t`; code outside React
 * (services, yup schemas, column definitions) imports `i18n` from here.
 */
import i18n, { type ParseKeys } from 'i18next'
import ICU from 'i18next-icu'
import { initReactI18next } from 'react-i18next'
import { en } from './locales/en'

export const DEFAULT_LOCALE = 'en'

void i18n
  .use(new ICU())
  .use(initReactI18next)
  .init({
    resources: { en: { translation: en } },
    // The browser's locale: messages fall back to `en`, while dates and numbers
    // keep the browser's region (en-GB → 05/12/2026). The tenant's default comes later.
    lng: navigator.language || DEFAULT_LOCALE,
    fallbackLng: DEFAULT_LOCALE,
    initAsync: false,
    returnNull: false,
    // React escapes rendered text; escaping here would double-encode.
    interpolation: { escapeValue: false },
  })

document.documentElement.lang = i18n.language

/** A yup message looked up when the field is validated, so it follows the current language. */
export function lazyT(key: ParseKeys, values?: Record<string, unknown>) {
  return () => i18n.t(key, values ?? {})
}

export default i18n
