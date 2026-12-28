import * as yup from 'yup'
import { lazyT } from '@/i18n'

const numberRequired = lazyT('validation.number.required')

// The limits mirror internal/secpolicy/validation_setting.go (validateMFAConfig).
const MFA_LIMITS = {
  trustedDevicePeriodDays: 365,
  gracePeriodDays: 90,
  adminGracePeriodDays: 90,
} as const

export const mfaConfigSchema = yup.object({
  mode: yup.string().oneOf(['disabled', 'optional', 'enforced']).required(),
  allowed_methods: yup.array().of(yup.string().defined()).min(1, lazyT('security.mfa.form.selectMethod')).required(),
  preferred_method: yup.string().required(),
  totp_issuer: yup.string().trim().required(lazyT('validation.securityRules.issuerRequired')),
  totp_digits: yup.number().oneOf([6, 8]).required(),
  totp_period_seconds: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .min(30, lazyT('validation.number.atLeast', { min: 30 }))
    .max(90, lazyT('validation.number.cannotExceed', { max: 90 })),
  trusted_device_period_days: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(MFA_LIMITS.trustedDevicePeriodDays, lazyT('validation.number.cannotExceed', { max: MFA_LIMITS.trustedDevicePeriodDays })),
  grace_period_days: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(MFA_LIMITS.gracePeriodDays, lazyT('validation.number.cannotExceed', { max: MFA_LIMITS.gracePeriodDays })),
  // The server takes 0 (no recovery codes) or 8 to 16.
  recovery_codes_count: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .test('zero-or-8-16', lazyT('validation.securityRules.recoveryCodesRange'), (value) => value === 0 || (value >= 8 && value <= 16)),
  admin_grace_period_days: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(MFA_LIMITS.adminGracePeriodDays, lazyT('validation.number.cannotExceed', { max: MFA_LIMITS.adminGracePeriodDays })),
  allow_sms: yup.boolean().required(),
  allow_email_otp: yup.boolean().required(),
  require_mfa_for_sensitive_actions: yup.boolean().required(),
  step_up_ttl_minutes: yup
    .number()
    .typeError(numberRequired)
    .required(numberRequired)
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(60, lazyT('validation.number.cannotExceed', { max: 60 })),
})

export type MfaConfigFormData = yup.InferType<typeof mfaConfigSchema>
