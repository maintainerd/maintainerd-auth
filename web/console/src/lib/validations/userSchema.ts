import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { isValidEmail, isValidPhone } from './regex'
import type { PasswordConfigPublic } from '@/services/api/tenants/types'
import { minChars, maxChars } from './stringLength'

function buildPasswordValidation(cfg?: PasswordConfigPublic) {
  let schema = yup.string().required(lazyT('validation.user.passwordRequired'))

  const minLen = cfg?.min_length ?? 8
  const maxLen = cfg?.max_length ?? 128
  schema = schema
    .test(minChars(minLen, lazyT('validation.user.passwordMin', { min: minLen })))
  if (maxLen > 0) {
    schema = schema.test(maxChars(maxLen, lazyT('validation.user.passwordMax', { max: maxLen })))
  }
  if (cfg?.require_uppercase ?? true) {
    schema = schema.matches(/[A-Z]/, lazyT('validation.user.passwordUppercase'))
  }
  if (cfg?.require_lowercase ?? true) {
    schema = schema.matches(/[a-z]/, lazyT('validation.user.passwordLowercase'))
  }
  if (cfg?.require_number ?? true) {
    schema = schema.matches(/[0-9]/, lazyT('validation.user.passwordNumber'))
  }
  if (cfg?.require_symbol ?? true) {
    schema = schema.matches(
      /[!@#$%^&*()_+\-=[\]{};':"\\|,.<>/?]/,
      lazyT('validation.user.passwordSpecial'),
    )
  }
  return schema
}

export function buildUserSchema(cfg?: PasswordConfigPublic) {
  return yup.object({
    username: yup
      .string()
      .required(lazyT('validation.user.usernameRequired'))
      .test(minChars(3, lazyT('validation.user.usernameMin', { min: 3 })))
      .test(maxChars(50, lazyT('validation.user.usernameMax', { max: 50 })))
      .matches(
        // No @: the server refuses email-shaped usernames (they would capture
        // that address's login).
        /^[a-zA-Z0-9._-]+$/,
        lazyT('validation.user.usernamePattern')
      ),
    email: yup
      .string()
      .required(lazyT('validation.user.emailRequired'))
      .test(maxChars(254, lazyT('validation.user.emailMax', { max: 254 })))
      .test('email-format', lazyT('validation.user.emailInvalid'), (value) =>
        !!value && isValidEmail(value)
      ),
    phone: yup
      .string()
      .transform((value) => (value === '' ? undefined : value))
      .optional()
      .test('phone-format', lazyT('validation.user.phoneInvalid'), (value) =>
        !value || isValidPhone(value)
      ),
    password: yup
      .string()
      .when('$isCreating', {
        is: true,
        then: () => buildPasswordValidation(cfg),
        otherwise: (s) => s.optional()
      }),
    status: yup
      .string()
      .oneOf(['active', 'inactive', 'pending', 'suspended'], lazyT('validation.user.statusInvalid'))
      .required(lazyT('validation.user.statusRequired')),
  })
}
