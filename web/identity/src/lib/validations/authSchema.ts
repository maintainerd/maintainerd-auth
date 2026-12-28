/**
 * Authentication Form Validation Schemas
 * Yup validation schemas for authentication-related forms
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import type { PasswordConfigPublic } from '@/services/api/tenants/types'

// RFC 5321 / internal/platform/valid IsValidEmail: the server refuses an address
// over 254 characters, so the forms stop at the same number (UIX-248).
export const EMAIL_MAX_LENGTH = 254
// internal/authn validation_login: a sign-in password is 1-128 characters (UIX-247).
export const LOGIN_PASSWORD_MAX_LENGTH = 128

const CONSENT_REQUIRED_MESSAGE = lazyT('validation.consent.required')

// Required Terms-of-Service / Privacy acceptance. Used on account-creation forms
// so the consent the backend records at registration reflects an explicit,
// user-driven agreement (compliance) rather than a silent default.
export function acceptTermsValidation() {
  return yup
    .boolean()
    .oneOf([true], CONSENT_REQUIRED_MESSAGE)
    .required(CONSENT_REQUIRED_MESSAGE)
}

export function buildPasswordValidation(cfg?: PasswordConfigPublic) {
  let schema = yup.string().required(lazyT('validation.password.required'))

  const minLen = cfg?.min_length ?? 12
  const maxLen = cfg?.max_length ?? 128
  schema = schema.test(
    'minimum-character-length',
    lazyT('validation.password.minLength', { min: minLen }),
    (value) => !value || Array.from(value).length >= minLen,
  )
  if (maxLen > 0) {
    schema = schema.test(
      'maximum-character-length',
      lazyT('validation.password.maxLength', { max: maxLen }),
      (value) => !value || Array.from(value).length <= maxLen,
    )
  }
  if (cfg?.require_uppercase) {
    schema = schema.matches(/[A-Z]/, lazyT('validation.password.uppercase'))
  }
  if (cfg?.require_lowercase) {
    schema = schema.matches(/[a-z]/, lazyT('validation.password.lowercase'))
  }
  if (cfg?.require_number) {
    schema = schema.matches(/[0-9]/, lazyT('validation.password.digit'))
  }
  if (cfg?.require_symbol) {
    schema = schema.matches(/[!@#$%^&*()_+\-=[\]{};':"\\|,.<>/?]/, lazyT('validation.password.symbol'))
  }
  return schema
}

export function buildLoginSchema() {
  return yup.object({
    // Sign-in accepts a USERNAME or an email: the backend looks the identifier
    // up by username first and falls back to email (authn.service_login). This
    // enforced .email(), so any account whose username was not email-shaped —
    // every admin-created user, since usernames are only length-checked — could
    // never sign in through this app. The client rejected the input before it
    // was ever sent, and the field label said "Email", so there was no clue.
    email: yup
      .string()
      .trim()
      .required(lazyT('validation.login.identifierRequired'))
      .max(255, lazyT('validation.login.identifierMaxLength', { max: 255 })),
    // Existing passwords remain valid after an administrator strengthens the
    // tenant policy. Complexity rules apply only when a password is created or
    // changed; login should validate presence and let the server authenticate.
    password: yup
      .string()
      .required(lazyT('validation.password.required'))
      .test(
        'maximum-character-length',
        lazyT('validation.password.maxLength', { max: LOGIN_PASSWORD_MAX_LENGTH }),
        (value) => !value || Array.from(value).length <= LOGIN_PASSWORD_MAX_LENGTH,
      ),
  })
}

export interface LoginFormData {
  email: string
  password: string
}

// Register Form Schema (config-driven)
// Mirrors buildLoginSchema: the password rules come from the tenant's
// password_config so registration enforces the same policy the backend does.
// Which extra fields the resolved registration context demands. Client-side
// conditionality is UX only — the server enforces required_fields regardless.
export interface RegisterFieldRequirements {
  fullname?: boolean
  phone?: boolean
}

// Mirrors internal/platform/valid/valid.go IsValidPhoneNumber: the regex plus the
// 7-15 digit count. A leading zero is rejected there, so the message says how to
// satisfy it rather than just declaring the value invalid.
const PHONE_SHAPE = /^[+]?[1-9][\d\s\-().]{6,20}$/
const PHONE_MESSAGE = lazyT('validation.register.phoneFormat')

export function isPhoneNumber(value: string): boolean {
  const digits = value.replace(/\D/g, '')
  if (digits.length < 7 || digits.length > 15) return false
  return PHONE_SHAPE.test(value)
}

export function buildRegisterSchema(cfg?: PasswordConfigPublic, required?: RegisterFieldRequirements) {
  return yup.object({
    fullname: required?.fullname
      ? yup.string().trim().required(lazyT('validation.register.fullnameRequired')).max(255, lazyT('validation.register.fullnameMaxLength', { max: 255 }))
      : yup.string().trim().max(255, lazyT('validation.register.fullnameMaxLength', { max: 255 })).optional(),
    phone: required?.phone
      ? yup
          .string()
          .trim()
          .required(lazyT('validation.register.phoneRequired'))
          .test('phone-format', PHONE_MESSAGE, (v) => !!v && isPhoneNumber(v))
      : yup
          .string()
          .trim()
          .optional()
          .test('phone-format', PHONE_MESSAGE, (v) => !v || isPhoneNumber(v)),
    email: yup
      .string()
      .required(lazyT('validation.email.required'))
      .email(lazyT('validation.email.invalid'))
      .max(EMAIL_MAX_LENGTH, lazyT('validation.email.maxLength', { max: EMAIL_MAX_LENGTH })),
    password: buildPasswordValidation(cfg),
    confirmPassword: yup
      .string()
      .required(lazyT('validation.password.confirmRequired'))
      .oneOf([yup.ref('password')], lazyT('validation.password.mismatch')),
    acceptTerms: acceptTermsValidation(),
  })
}

// Register Form Schema (static fallback — kept for back-compat / typing)
export const registerSchema = yup.object({
  email: yup
    .string()
    .required(lazyT('validation.email.required'))
    .email(lazyT('validation.email.invalid'))
    .max(EMAIL_MAX_LENGTH, lazyT('validation.email.maxLength', { max: EMAIL_MAX_LENGTH })),
  password: yup
    .string()
    .required(lazyT('validation.password.required'))
    .min(8, lazyT('validation.password.minLength', { min: 8 }))
    .matches(
      /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[@$!%*?&])[A-Za-z\d@$!%*?&]/,
      lazyT('validation.password.complexity'),
    ),
  confirmPassword: yup
    .string()
    .required(lazyT('validation.password.confirmRequired'))
    .oneOf([yup.ref('password')], lazyT('validation.password.mismatch')),
  acceptTerms: acceptTermsValidation(),
})

// Declared explicitly rather than inferred from `registerSchema`: the static
// schema is only the back-compat fallback, so inference would silently omit the
// conditional fields that buildRegisterSchema adds.
export type RegisterFormData = yup.InferType<typeof registerSchema> & {
  fullname?: string
  phone?: string
}

// Forgot Password Form Schema
export const forgotPasswordSchema = yup.object({
  email: yup
    .string()
    .required(lazyT('validation.email.required'))
    .email(lazyT('validation.email.invalid'))
    .max(EMAIL_MAX_LENGTH, lazyT('validation.email.maxLength', { max: EMAIL_MAX_LENGTH }))
})

export type ForgotPasswordFormData = yup.InferType<typeof forgotPasswordSchema>

export function buildResetPasswordSchema(cfg?: PasswordConfigPublic) {
  return yup.object({
    password: buildPasswordValidation(cfg),
    confirmPassword: yup
      .string()
      .required(lazyT('validation.password.confirmRequired'))
      .oneOf([yup.ref('password')], lazyT('validation.password.mismatch')),
  })
}

export const resetPasswordSchema = buildResetPasswordSchema()

export type ResetPasswordFormData = yup.InferType<typeof resetPasswordSchema>
