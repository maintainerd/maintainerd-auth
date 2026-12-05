/**
 * User wording for the error codes the backend sends (RFC 6749 protocol codes
 * and the app envelope's `code`). One table, in the catalog under
 * `errors.codes`, so no screen prints a bare code (UIX-104, UIX-117).
 */
import i18n from '@/i18n'
import { en } from '@/i18n/locales/en'

type ErrorCodeWithCopy = keyof typeof en.errors.codes

function hasCopy(code: string): code is ErrorCodeWithCopy {
  return Object.hasOwn(en.errors.codes, code)
}

export function errorCopy(code: string | undefined): string | undefined {
  return code && hasCopy(code) ? i18n.t(`errors.codes.${code}`) : undefined
}
