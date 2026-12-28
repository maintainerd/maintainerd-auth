import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const threatDetectionSettingsSchema = yup.object({
  brute_force_detection_enabled: yup.boolean().required(),
  impossible_travel_detection_enabled: yup.boolean().required(),
  new_device_notification_enabled: yup.boolean().required(),
  velocity_check_enabled: yup.boolean().required(),
  risk_based_step_up_enabled: yup.boolean().required(),
  compromised_credential_monitoring_enabled: yup.boolean().required(),
  ip_reputation_check_enabled: yup.boolean().required(),
  block_tor_exit_nodes: yup.boolean().required(),
  risk_step_up_threshold: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(100, lazyT('validation.number.cannotExceed', { max: 100 }))
    .test('not-above-block', function (value) {
      const block = this.parent.risk_block_threshold
      if (value == null || typeof block !== 'number' || value <= block) return true
      return this.createError({ message: lazyT('validation.securityRules.stepUpAboveBlock', { max: block })() })
    }),
  risk_block_threshold: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(100, lazyT('validation.number.cannotExceed', { max: 100 })),
  velocity_failures_per_ip_per_hour: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(10000, lazyT('validation.number.cannotExceed', { max: 10000 })),
  distinct_accounts_per_ip_per_hour: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(10000, lazyT('validation.number.cannotExceed', { max: 10000 })),
}).required()

export type ThreatDetectionSettingsFormData = yup.InferType<typeof threatDetectionSettingsSchema>
