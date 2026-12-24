import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const PASSWORD_POLICY_LIMITS = {
  // Mirrors internal/secpolicy/validation_setting.go. The backend rejects
  // anything outside these bounds; declaring them here only saves a round trip.
  // minLength stays at 1 to match the backend floor — see the comment on
  // minPasswordMinLength there for why raising it is a breaking change. The
  // recommended minimum lives in PASSWORD_POLICY_DEFAULTS and the field hint.
  minLength: 1,
  maxLength: 128,
  maxHistoryCount: 24,
  maxAgeDays: 3650,
  maxTemporaryPasswordValidityHours: 720,
} as const

/**
 * The shipped tenant baseline, mirroring internal/secpolicy/defaults_setting.go.
 *
 * This is the NIST SP 800-63B posture: length over composition. The four
 * `require_*` rules default to FALSE on purpose — mandatory character classes
 * push people toward "Password1!" and measurably reduce entropy. Length,
 * breach screening and the common-password list do the real work.
 */
export const PASSWORD_POLICY_DEFAULTS = {
  min_length: 12,
  max_length: 128,
  require_uppercase: false,
  require_lowercase: false,
  require_number: false,
  require_symbol: false,
  reject_common_passwords: true,
  check_hibp: true,
  password_history_count: 5,
  max_age_days: 0,
  temporary_password_validity_hours: 72,
  hash_algorithm: 'argon2id',
  min_strength_score: 2,
} as const

export const passwordPoliciesSchema = yup.object({
  min_length: yup
    .number()
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.passwordPolicies.minLengthRequired'))
    .min(PASSWORD_POLICY_LIMITS.minLength, lazyT('validation.number.atLeast', { min: PASSWORD_POLICY_LIMITS.minLength }))
    .max(PASSWORD_POLICY_LIMITS.maxLength, lazyT('validation.number.cannotExceed', { max: PASSWORD_POLICY_LIMITS.maxLength })),
  max_length: yup
    .number()
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.passwordPolicies.maxLengthRequired'))
    .min(64, lazyT('validation.number.atLeast', { min: 64 }))
    .max(PASSWORD_POLICY_LIMITS.maxLength, lazyT('validation.number.cannotExceed', { max: PASSWORD_POLICY_LIMITS.maxLength }))
    .test(
      'not-less-than-minimum',
      lazyT('validation.passwordPolicies.maxLengthNotLessThanMin'),
      function (value) {
        return value >= this.parent.min_length
      },
    ),
  require_uppercase: yup.boolean().required(),
  require_lowercase: yup.boolean().required(),
  require_number: yup.boolean().required(),
  require_symbol: yup.boolean().required(),
  reject_common_passwords: yup.boolean().required(),
  check_hibp: yup.boolean().required(),
  password_history_count: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.number.required'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(PASSWORD_POLICY_LIMITS.maxHistoryCount, lazyT('validation.number.cannotExceed', { max: PASSWORD_POLICY_LIMITS.maxHistoryCount })),
  max_age_days: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.number.required'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(PASSWORD_POLICY_LIMITS.maxAgeDays, lazyT('validation.passwordPolicies.maxAgeDaysMax', { max: PASSWORD_POLICY_LIMITS.maxAgeDays })),
  temporary_password_validity_hours: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.number.required'))
    .min(1, lazyT('validation.passwordPolicies.temporaryPasswordValidityHoursMin', { min: 1 }))
    .max(
      PASSWORD_POLICY_LIMITS.maxTemporaryPasswordValidityHours,
      lazyT('validation.passwordPolicies.temporaryPasswordValidityHoursMax', {
        max: PASSWORD_POLICY_LIMITS.maxTemporaryPasswordValidityHours,
      }),
    ),
  hash_algorithm: yup
    .string()
    .required(lazyT('validation.passwordPolicies.hashAlgorithmRequired'))
    .oneOf(['argon2id', 'bcrypt', 'scrypt', 'pbkdf2'], lazyT('validation.passwordPolicies.hashAlgorithmInvalid')),
  min_strength_score: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .required(lazyT('validation.number.required'))
    .min(0, lazyT('validation.passwordPolicies.minStrengthScoreRange', { min: 0, max: 4 }))
    .max(4, lazyT('validation.passwordPolicies.minStrengthScoreRange', { min: 0, max: 4 })),
}).required()

export type PasswordPoliciesFormData = yup.InferType<typeof passwordPoliciesSchema>
