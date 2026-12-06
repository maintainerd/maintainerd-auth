import 'i18next'
import type { en } from './locales/en'

// Typed keys: a misspelt or missing key is a compile error (UIX-018, UIX-117).
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof en }
  }
}
