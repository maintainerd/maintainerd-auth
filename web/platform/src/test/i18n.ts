/**
 * The package's own tests read copy from this catalog. Each key is one the
 * shared code looks up, with the text both apps' `en` catalogs give it; the
 * apps type-check those keys against their own catalog when they compile this
 * source, and their tests render the real text.
 */
import i18n from 'i18next'
import ICU from 'i18next-icu'
import { initReactI18next } from 'react-i18next'

const translation = {
  components: {
    api: {
      failedTo: { checkPassword: 'Failed to check password', disableTOTP: 'Failed to disable TOTP' },
      sendSignInLinkFailed: 'Failed to send sign-in link',
      stepUpUnavailable: 'Step-up authentication is not available',
      tenantBootstrapFailed: 'Failed to bootstrap tenant from domain',
    },
    form: { selectOption: 'Select an option' },
    mfaMethods: {
      totp: { label: 'Authenticator app', codeLabel: 'Authenticator app code' },
      webauthn: { label: 'Passkey' },
      sms: { label: 'Text message', codeLabel: 'Text message code' },
      emailOtp: { label: 'Email OTP', codeLabel: 'Email OTP code' },
      backupCode: { label: 'Backup code' },
    },
    userAgent: { unknownDevice: 'Unknown device', browserOnOs: '{browser} on {os}' },
    webauthn: { cancelled: 'Passkey verification was cancelled' },
  },
}

void i18n.use(new ICU()).use(initReactI18next).init({
  resources: { en: { translation } },
  lng: 'en',
  fallbackLng: 'en',
  initAsync: false,
  interpolation: { escapeValue: false },
})
