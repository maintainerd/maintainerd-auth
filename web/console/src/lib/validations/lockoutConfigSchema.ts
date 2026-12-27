import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const lockoutConfigSchema = yup.object({
  enabled: yup.boolean().required(),
  max_failed_attempts: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(100, lazyT('validation.number.cannotExceed', { max: 100 })),
  lockout_duration_minutes: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(525600, lazyT('validation.number.cannotExceed', { max: 525600 })),
  progressive_lockout: yup.boolean().required(),
  auto_unlock: yup.boolean().required(),
  reset_count_on_success: yup.boolean().required(),
  observation_window_minutes: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(525600, lazyT('validation.number.cannotExceed', { max: 525600 })),
  max_lockout_duration_minutes: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(525600, lazyT('validation.number.cannotExceed', { max: 525600 }))
    .test('not-below-duration', function (value) {
      const duration = this.parent.lockout_duration_minutes
      if (value == null || typeof duration !== 'number' || value >= duration) return true
      return this.createError({ message: lazyT('validation.securityRules.maxLockoutBelowDuration', { min: duration })() })
    }),
  progression_reset_hours: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(8760, lazyT('validation.number.cannotExceed', { max: 8760 })),
  notify_user_on_lockout: yup.boolean().required(),
}).required()

export type LockoutConfigFormData = yup.InferType<typeof lockoutConfigSchema>
