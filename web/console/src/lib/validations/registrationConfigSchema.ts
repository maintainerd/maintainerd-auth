import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const registrationConfigSchema = yup.object({
  self_registration_enabled: yup.boolean().required(),
  require_email_verification: yup.boolean().required(),
  require_phone_verification: yup.boolean().required(),
  auto_confirm_enabled: yup.boolean().required(),
  verification_token_ttl_hours: yup
    .number()
    .required()
    .min(1, lazyT('validation.number.atLeast', { min: 1 })),
  captcha_on_signup: yup.boolean().required(),
  registration_rate_limit_per_ip_per_hour: yup
    .number()
    .required()
    .min(1, lazyT('validation.number.atLeast', { min: 1 })),
  account_deletion_grace_days: yup
    .number()
    .required()
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.registrationConfig.accountDeletionGraceDaysMin', { min: 0 }))
    .max(30, lazyT('validation.number.atMost', { max: 30 })),
  allowed_email_domains: yup.array().of(yup.string().defined()).required(),
  blocked_email_domains: yup.array().of(yup.string().defined()).required(),
}).required()

export type RegistrationConfigFormData = yup.InferType<typeof registrationConfigSchema>
