import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const registrationConfigSchema = yup.object({
  self_registration_enabled: yup.boolean().required(),
  require_email_verification: yup.boolean().required(),
  require_phone_verification: yup.boolean().required(),
  // The server refuses auto-confirm together with required email verification.
  auto_confirm_enabled: yup
    .boolean()
    .required()
    .test('not-with-verification', lazyT('validation.registrationConfig.autoConfirmWithVerification'), function (value) {
      return !(value === true && this.parent.require_email_verification === true)
    }),
  verification_token_ttl_hours: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(8760, lazyT('validation.number.cannotExceed', { max: 8760 })),
  captcha_on_signup: yup.boolean().required(),
  registration_rate_limit_per_ip_per_hour: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(10000, lazyT('validation.number.cannotExceed', { max: 10000 })),
  account_deletion_grace_days: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.registrationConfig.accountDeletionGraceDaysMin', { min: 0 }))
    .max(30, lazyT('validation.number.atMost', { max: 30 })),
  allowed_email_domains: yup.array().of(yup.string().defined()).required(),
  blocked_email_domains: yup.array().of(yup.string().defined()).required(),
}).required()

export type RegistrationConfigFormData = yup.InferType<typeof registrationConfigSchema>
